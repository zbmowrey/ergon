package contract

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestTaskGetDescribesEveryIncludeWord: what task.get's include accepts is what its MCP schema
// lists, its descriptions name and its answer's schema declares, neither more nor less (ERG-2434).
func TestTaskGetDescribesEveryIncludeWord(t *testing.T) {
	t.Parallel()
	words := slices.Sorted(slices.Values(transport.IncludeWords()))
	same := func(where string, got []string) {
		t.Helper()
		if got = slices.Sorted(slices.Values(got)); !slices.Equal(got, words) {
			t.Errorf("%s names %v, include takes %v", where, got, words)
		}
	}
	o, ok := SharedOperation(ops.OpTaskGet)
	if !ok {
		t.Fatal("no contract for task.get")
	}
	args := 0
	for _, m := range o.args {
		if m.name == "include" {
			args++
			same("the description of include", describedWords(t, m.schema))
			if m.only == domain.SurfaceMCP {
				same("the enum of include", enumWords(m.schema))
			}
		}
	}
	if args != 2 {
		t.Errorf("include is declared %d times, want once for REST and once for MCP", args)
	}
	same("the answer's schema", askedLists(t, TaskGot()))
}

// describedWords are the words an include argument's description names, before its "(".
func describedWords(t *testing.T, s *Schema) []string {
	t.Helper()
	found := regexp.MustCompile(`: ([a-z_, ]+) \(`).FindStringSubmatch(s.Description)
	if found == nil {
		t.Fatalf("no list of words in %q", s.Description)
	}
	return strings.Split(found[1], ", ")
}

// enumWords are the words a list argument allows; none when it is not a list.
func enumWords(s *Schema) []string {
	var words []string
	if s.Items == nil {
		return words
	}
	for _, v := range s.Items.Enum {
		word, _ := v.(string)
		words = append(words, word)
	}
	return words
}

// askedLists are the answer's members that say they come with include=<their name>.
func askedLists(t *testing.T, s *Schema) []string {
	t.Helper()
	asked := regexp.MustCompile(`include=([a-z_]+)`)
	var names []string
	for name, p := range s.Properties {
		if found := asked.FindStringSubmatch(p.Description); found != nil {
			if found[1] != name {
				t.Errorf("%s says it comes with include=%s", name, found[1])
			}
			names = append(names, name)
		}
	}
	return names
}
