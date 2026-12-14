package acceptance_test

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"
)

// S-12: read the events after a sequence number, with no gaps (docs/requirements/system.md).
// Writers file through REST and MCP at once; readers read through both.

var (
	writerOnce   sync.Once
	writerSecret string
)

// writeConcurrently files n tasks on each of the writers given, at once, and returns, per
// writer, the seqs of its tasks' events in the order it filed them. The writers are an agent of
// their own: 6n tasks as the owner would crowd its write rate (W2-34e).
func writeConcurrently(t *testing.T, n int) [][]float64 {
	t.Helper()
	writerOnce.Do(func() {
		_, writerSecret = agent(t, slug("s12-writer"), []string{"read", "produce"}, []string{"read", "produce"})
	})
	var writers []surface
	for range 3 {
		writers = append(writers, surfacesAs(t, writerSecret)...)
	}
	out := make([][]float64, len(writers))
	var wg sync.WaitGroup
	for i, w := range writers {
		wg.Go(func() {
			for j := range n {
				got := w.file(t, map[string]any{"title": unique(fmt.Sprintf("S12 writer %d task %d", i, j))}, "")
				if got.code != "" {
					t.Errorf("writer %d: refused %s", i, got.code)
					return
				}
				out[i] = append(out[i], got.eventSeq)
			}
		})
	}
	wg.Wait()
	return out
}

// readUntil reads event.list from after, page by page, until stop is closed and a last read
// after it is done, and returns every seq in the order it saw them. Between polls that reach the
// end it waits pollEvery, and before stop it reads at most readerBudget pages, so the readers stay
// well inside the actor's read rate (600 a minute, 04#11), which every other test of the suite
// shares, however long the writers take.
func readUntil(t *testing.T, read func(after int64) ([]int64, bool), after int64, stop <-chan struct{}) []int64 {
	t.Helper()
	var seen []int64
	reads := 0
	for done := false; ; {
		if reads >= readerBudget {
			<-stop
		}
		select {
		case <-stop:
			done = true
		default:
		}
		limit := readerBudget - reads
		if done {
			limit = -1
		}
		seqs, n := readPages(read, after, limit)
		reads += n
		seen = append(seen, seqs...)
		if len(seqs) > 0 {
			after = seqs[len(seqs)-1]
		}
		if done {
			return seen
		}
		time.Sleep(pollEvery)
	}
}

// readPages reads page after page from after until there is no more or it has read limit pages
// (no limit when limit < 0), and returns the seqs and how many reads it took.
func readPages(read func(after int64) ([]int64, bool), after int64, limit int) (seen []int64, reads int) {
	for limit < 0 || reads < limit {
		seqs, more := read(after)
		reads++
		seen = append(seen, seqs...)
		if len(seqs) > 0 {
			after = seqs[len(seqs)-1]
		}
		if !more {
			break
		}
	}
	return seen, reads
}

// pollEvery is how long a reader waits after reaching the end before it reads again; readerBudget
// is the most pages one reader reads before the writers finish (then it reads once more to the end).
const (
	pollEvery    = 40 * time.Millisecond
	readerBudget = 60
)

func restReader(t *testing.T) func(int64) ([]int64, bool) {
	return func(after int64) ([]int64, bool) {
		status, page := api(t, http.MethodGet, "/events?limit=7&after_seq="+strconv.FormatInt(after, 10), nil, "")
		if status != http.StatusOK {
			t.Errorf("event.list: %d %v", status, page)
			return nil, false
		}
		return seqsOf(page), page["next_cursor"] != nil
	}
}

func mcpReader(t *testing.T) func(int64) ([]int64, bool) {
	cs := mcpSession(t)
	return func(after int64) ([]int64, bool) {
		page, code := tool(t, cs, "event_list", map[string]any{"after_seq": after, "limit": 7})
		if code != "" {
			t.Errorf("event_list: %s", code)
			return nil, false
		}
		_, more := page["next_cursor"]
		return seqsOf(page), more
	}
}

func seqsOf(page map[string]any) []int64 {
	items, _ := page["items"].([]any)
	out := make([]int64, 0, len(items))
	for _, item := range items {
		e, _ := item.(map[string]any)
		out = append(out, int64(num(e["seq"])))
	}
	return out
}

// readWhileWriting runs one reader per surface while writers file, and returns what each saw.
func readWhileWriting(t *testing.T, start int64) (perWriter [][]float64, seen map[string][]int64) {
	t.Helper()
	stop := make(chan struct{})
	seen = map[string][]int64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, read := range map[string]func(int64) ([]int64, bool){"rest": restReader(t), "mcp": mcpReader(t)} {
		wg.Go(func() {
			s := readUntil(t, read, start, stop)
			mu.Lock()
			seen[name] = s
			mu.Unlock()
		})
	}
	perWriter = writeConcurrently(t, 8)
	close(stop)
	wg.Wait()
	return perWriter, seen
}

func TestS12_AC1_ConcurrentWritersAreReadInCommitOrderNeverGoingBack(t *testing.T) {
	start := highWater(t)
	perWriter, seen := readWhileWriting(t, start)
	for i, seqs := range perWriter {
		for j := 1; j < len(seqs); j++ {
			if seqs[j] <= seqs[j-1] {
				t.Errorf("writer %d: its task %d committed after task %d but has seq %v, not above %v", i, j, j-1, seqs[j], seqs[j-1])
			}
		}
	}
	for name, s := range seen {
		for i := 1; i < len(s); i++ {
			if s[i] <= s[i-1] {
				t.Fatalf("%s reader: seq %d came after %d, below a number it had passed", name, s[i], s[i-1])
			}
		}
	}
}

func TestS12_AC2_AReaderSeesNoGapThatFillsInLater(t *testing.T) {
	start := highWater(t)
	_, seen := readWhileWriting(t, start)
	end := highWater(t)
	var later []int64
	for _, e := range eventsAfter(t, start, 200) {
		if s := int64(num(e["seq"])); s <= end {
			later = append(later, s)
		}
	}
	for i, s := range later {
		if s != start+int64(i)+1 {
			t.Fatalf("seq %d at place %d: the sequence from %d has a gap", s, i, start)
		}
	}
	for name, s := range seen {
		for i := range s {
			if i >= len(later) || s[i] != later[i] {
				t.Fatalf("%s reader saw %v; read again afterwards the events are %v", name, s, later)
			}
		}
	}
}

func TestS12_AC3_MoreEventsThanOneReadSaysToAskAgainFromTheLast(t *testing.T) {
	start := highWater(t)
	for _, s := range surfaces(t) {
		for range 2 {
			if got := s.file(t, map[string]any{"title": unique("S12 AC3")}, ""); got.code != "" {
				t.Fatalf("refused: %s", got.code)
			}
		}
	}
	for name, read := range map[string]func(int64) ([]int64, bool){"rest": pageOf2(t, false), "mcp": pageOf2(t, true)} {
		first, more := read(start)
		if len(first) != 2 || !more {
			t.Fatalf("%s: the first page %v (more %v), want 2 events and a cursor", name, first, more)
		}
		next, _ := read(first[1])
		if len(next) == 0 || next[0] != first[1]+1 {
			t.Errorf("%s: asked again from %d, got %v", name, first[1], next)
		}
	}
}

// pageOf2 reads pages of two events through REST, or through MCP when overMCP.
func pageOf2(t *testing.T, overMCP bool) func(int64) ([]int64, bool) {
	if overMCP {
		cs := mcpSession(t)
		return func(after int64) ([]int64, bool) {
			page, code := tool(t, cs, "event_list", map[string]any{"after_seq": after, "limit": 2})
			if code != "" {
				t.Fatalf("event_list: %s", code)
			}
			cursor, more := page["next_cursor"]
			return seqsOf(page), more && cursor != ""
		}
	}
	return func(after int64) ([]int64, bool) {
		status, page := api(t, http.MethodGet, "/events?limit=2&after_seq="+strconv.FormatInt(after, 10), nil, "")
		if status != http.StatusOK {
			t.Fatalf("event.list: %d", status)
		}
		return seqsOf(page), page["next_cursor"] != nil
	}
}
