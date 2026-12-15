package harness_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
)

// seeded is what seed made that a row names: the link, the attachment, the file and the attempt.
type seeded struct{ link, attachment, file, held, comment string }

// seed files ERG-1 to ERG-7 over REST, the same on both cores, makes ERG-2 depend on ERG-1, points
// ERG-1 at a web page and stores a file on it, readies ERG-4 and ERG-5 and claims ERG-5 (the
// environment token's agent holds it), and hands ERG-6 and ERG-7 in for review; it returns the rows' ids.
func seed(t *testing.T, h harness.Core) seeded {
	t.Helper()
	api := rest.New(h.Core, cfg)
	var made struct {
		ID      string `json:"id"`
		Attempt struct {
			ID string `json:"id"`
		} `json:"attempt"`
	}
	var out seeded
	for _, c := range []call{
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed"}`, key: "seed-erg-1"},
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed two","goal":"g","lane":"any","requires_approval":true}`, key: "seed-erg-2"},
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed three","goal":"g","lane":"any"}`, key: "seed-erg-3"},
		{method: http.MethodPost, path: "/links", body: `{"from":"ERG-2","to":"ERG-1","kind":"depends_on"}`, key: "seed-link"},
		{method: http.MethodPost, path: "/tasks/ERG-1/attachments", body: `{"kind":"link","url":"https://example.com/seed"}`, key: "seed-attachment"},
		{method: http.MethodPost, path: "/tasks/ERG-1/comments", body: `{"body":"Seed comment"}`, key: "seed-comment"},
		{method: http.MethodPost, path: "/tasks/ERG-1/attachments/upload?file_name=seed.txt", body: "Seed file", key: "seed-file"},
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed four","goal":"g","lane":"any"}`, key: "seed-erg-4"},
		{method: http.MethodPost, path: "/tasks/ERG-4/ready", body: `{}`, key: "seed-ready-4"},
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed five","goal":"g","lane":"any"}`, key: "seed-erg-5"},
		{method: http.MethodPost, path: "/tasks/ERG-5/ready", body: `{}`, key: "seed-ready-5"},
		{method: http.MethodPost, path: "/queue/claim", body: `{"task":"ERG-5"}`, key: "seed-claim"},
	} {
		res := restDo(t, api, cfg.Token, c)
		if (res.Code != http.StatusCreated && res.Code != http.StatusOK) || json.Unmarshal(res.Body.Bytes(), &made) != nil {
			t.Fatalf("seed: %d %s", res.Code, res.Body)
		}
		switch c.key {
		case "seed-link":
			out.link = made.ID
		case "seed-attachment":
			out.attachment = made.ID
		case "seed-comment":
			out.comment = made.ID
		case "seed-file":
			out.file = made.ID
		case "seed-claim":
			out.held = made.Attempt.ID
		}
	}
	seedReviews(t, api)
	return out
}

// seedReviews files ERG-6 and ERG-7, which ask for review, and has the environment token's agent
// claim and finish each: both wait in in_review for the review rows.
func seedReviews(t *testing.T, api http.Handler) {
	t.Helper()
	var made struct {
		Attempt struct {
			ID string `json:"id"`
		} `json:"attempt"`
	}
	for _, n := range []string{"6", "7"} {
		for _, c := range []call{
			{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed review","goal":"g","lane":"any","review_required":true}`, key: "seed-erg-" + n},
			{method: http.MethodPost, path: "/tasks/ERG-" + n + "/ready", body: `{}`, key: "seed-ready-" + n},
			{method: http.MethodPost, path: "/queue/claim", body: `{"task":"ERG-` + n + `"}`, key: "seed-claim-" + n},
		} {
			res := restDo(t, api, cfg.Token, c)
			if (res.Code != http.StatusCreated && res.Code != http.StatusOK) || json.Unmarshal(res.Body.Bytes(), &made) != nil {
				t.Fatalf("seed: %d %s", res.Code, res.Body)
			}
		}
		finish := call{method: http.MethodPost, path: "/attempts/" + made.Attempt.ID + "/finish", body: `{"outcome":"done","summary":"Seed work"}`, key: "seed-finish-" + n}
		if res := restDo(t, api, cfg.Token, finish); res.Code != http.StatusOK {
			t.Fatalf("seed: %d %s", res.Code, res.Body)
		}
	}
}

// naming is the row with {link}, {attachment}, {file}, {held} and {comment} in its paths and arguments
// replaced by the seeded rows' ids.
func (r row) naming(s seeded) row {
	ids := map[string]string{"{link}": s.link, "{attachment}": s.attachment, "{file}": s.file, "{held}": s.held, "{comment}": s.comment}
	fill := func(c *call) *call {
		if c == nil {
			return nil
		}
		out := *c
		out.path, out.args = strings.NewReplacer("{link}", s.link, "{attachment}", s.attachment, "{file}", s.file, "{held}", s.held, "{comment}", s.comment).Replace(c.path), maps.Clone(c.args)
		for k, v := range out.args {
			if s, ok := v.(string); ok && ids[s] != "" {
				out.args[k] = ids[s]
			}
		}
		return &out
	}
	return row{accepted: *fill(&r.accepted), refused: fill(r.refused), before: fill(r.before)}
}
