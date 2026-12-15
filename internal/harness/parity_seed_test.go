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

// seeded is what seed made that a row names: the link, the attachment and the file.
type seeded struct{ link, attachment, file string }

// seed files ERG-1, ERG-2 and ERG-3 over REST, the same on both cores, makes ERG-2 depend on ERG-1
// points ERG-1 at a web page and stores a file on it; it returns the rows' ids.
func seed(t *testing.T, h harness.Core) seeded {
	t.Helper()
	api := rest.New(h.Core, cfg)
	var made struct {
		ID string `json:"id"`
	}
	var out seeded
	for _, c := range []call{
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed"}`, key: "seed-erg-1"},
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed two","goal":"g","lane":"any","requires_approval":true}`, key: "seed-erg-2"},
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Seed three","goal":"g","lane":"any"}`, key: "seed-erg-3"},
		{method: http.MethodPost, path: "/links", body: `{"from":"ERG-2","to":"ERG-1","kind":"depends_on"}`, key: "seed-link"},
		{method: http.MethodPost, path: "/tasks/ERG-1/attachments", body: `{"kind":"link","url":"https://example.com/seed"}`, key: "seed-attachment"},
		{method: http.MethodPost, path: "/tasks/ERG-1/attachments/upload?file_name=seed.txt", body: "Seed file", key: "seed-file"},
	} {
		res := restDo(t, api, cfg.Token, c)
		if res.Code != http.StatusCreated || json.Unmarshal(res.Body.Bytes(), &made) != nil {
			t.Fatalf("seed: %d %s", res.Code, res.Body)
		}
		switch c.key {
		case "seed-link":
			out.link = made.ID
		case "seed-attachment":
			out.attachment = made.ID
		case "seed-file":
			out.file = made.ID
		}
	}
	return out
}

// naming is the row with {link}, {attachment} and {file} in its paths and arguments replaced by
// the seeded rows' ids.
func (r row) naming(s seeded) row {
	ids := map[string]string{"{link}": s.link, "{attachment}": s.attachment, "{file}": s.file}
	fill := func(c *call) *call {
		if c == nil {
			return nil
		}
		out := *c
		out.path, out.args = strings.NewReplacer("{link}", s.link, "{attachment}", s.attachment, "{file}", s.file).Replace(c.path), maps.Clone(c.args)
		for k, v := range out.args {
			if s, ok := v.(string); ok && ids[s] != "" {
				out.args[k] = ids[s]
			}
		}
		return &out
	}
	return row{accepted: *fill(&r.accepted), refused: fill(r.refused), before: fill(r.before)}
}
