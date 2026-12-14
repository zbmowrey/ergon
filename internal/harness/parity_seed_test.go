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

// seeded is what seed made that a row names: the link and the attachment.
type seeded struct{ link, attachment string }

// seed files ERG-1, ERG-2 and ERG-3 over REST, the same on both cores, makes ERG-2 depend on ERG-1
// and points ERG-1 at a web page;
// it returns that link's id.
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
		}
	}
	return out
}

// naming is the row with {link} and {attachment} in its paths and arguments replaced by the seeded
// rows' ids.
func (r row) naming(s seeded) row {
	ids := map[string]string{"{link}": s.link, "{attachment}": s.attachment}
	fill := func(c *call) *call {
		if c == nil {
			return nil
		}
		out := *c
		out.path, out.args = strings.NewReplacer("{link}", s.link, "{attachment}", s.attachment).Replace(c.path), maps.Clone(c.args)
		for k, v := range out.args {
			if s, ok := v.(string); ok && ids[s] != "" {
				out.args[k] = ids[s]
			}
		}
		return &out
	}
	return row{accepted: *fill(&r.accepted), refused: fill(r.refused), before: fill(r.before)}
}
