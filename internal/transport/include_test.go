package transport_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/transport"
)

func TestParseIncludeTakesOnlyTheListsThatExist(t *testing.T) {
	if got, problem := transport.ParseInclude([]string{"attachments,attachments", ""}); problem != "" || len(got) != 1 || got[0] != "attachments" {
		t.Errorf("got %v %q", got, problem)
	}
	if got, problem := transport.ParseInclude(nil); problem != "" || got != nil {
		t.Errorf("no include: %v %q", got, problem)
	}
	for name, say := range map[string]string{"comments": "not included yet", "nope": "not a list"} {
		if _, problem := transport.ParseInclude([]string{"attachments," + name}); !strings.Contains(problem, say) {
			t.Errorf("%s: %q, want %q", name, problem, say)
		}
	}
}
