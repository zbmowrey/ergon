package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/tests"
)

// Sessions kept in the database store the User-Agent, so one that is not UTF-8 is refused before
// a session is written (ERG-1770).
func TestAUserAgentThatIsNotUTF8IsRefused(t *testing.T) {
	database := laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"})
	bad := "a" + string([]byte{0xff}) + "b"
	for _, path := range []string{"/", "/login", "/tasks"} {
		tests.New(t, database).WithHeader("User-Agent", bad).Get(path).AssertStatus(http.StatusBadRequest)
	}
	tests.New(t, database).WithHeader("User-Agent", "Sample/1.0 café 🚀").Get("/login").AssertOK()
}

func TestASavedViewWithUnstorableTextInItsQueryIsRefused(t *testing.T) {
	for _, query := range []string{"q=a%00b", "q=a%FFb", "a%00b=1"} {
		client := ownerOnList(t)
		client.Post("/views", url.Values{"name": {"ERG1770 bad"}, "kind": {"list"}, "query": {query}})
		client.Get("/views/erg1770-bad").AssertSee("ViewMissing")
	}
	client := ownerOnList(t)
	client.Post("/views", url.Values{"name": {"ERG1770 good"}, "kind": {"list"}, "query": {"q=caf%C3%A9"}})
	client.Get("/views/erg1770-good").AssertDontSee("ViewMissing")
}
