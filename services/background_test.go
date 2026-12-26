package services_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/services"
)

// save is one request that saves the session, and what the store holds after it.
type save struct {
	name, method, header, payload string
	existing                      bool
	user, want                    string
}

// writeDuring saves the session to the store as the request s would.
func writeDuring(t *testing.T, keeper services.SessionKeeper, s save) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), s.method, "/tasks", http.NoBody)
	if s.header != "" {
		req.Header.Set(services.BackgroundHeader, s.header)
	}
	services.BackgroundReads{}.Handle(web.NewRequest(req), func(r *web.Request) *web.Response {
		if err := keeper.Write(r.Context(), "s1", []byte(s.payload), session.Write{Existing: s.existing, UserID: s.user}); err != nil {
			t.Error(err)
		}
		return web.NoContent()
	})
}

// A live reload that loaded the session before a form was refused, and saves after it, must not
// write the session back without the refusal.
func TestO15_AC3_ABackgroundReadNeverChangesTheSession(t *testing.T) {
	keeper := services.SessionKeeper{Store: session.NewMemoryStore(time.Hour)}
	stored := func() string {
		got, err := keeper.Read(t.Context(), "s1")
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}
	steps := []save{
		{"a background read of a session that is gone", http.MethodGet, "1", "gone", true, "u1", ""},
		{"a new session is kept", http.MethodGet, "1", "new", false, "u1", "new"},
		{"a form's refusal is kept", http.MethodPost, "", "refused", true, "u1", "refused"},
		{"an overlapping live reload changes nothing", http.MethodGet, "1", "before", true, "u1", "refused"},
		{"the header on a POST means nothing", http.MethodPost, "1", "posted", true, "u1", "posted"},
		{"the page's own read saves", http.MethodGet, "", "read", true, "u1", "read"},
		{"a guest's page to return to is kept", http.MethodGet, "1", "return", true, "", "return"},
	}
	for _, s := range steps {
		writeDuring(t, keeper, s)
		if got := stored(); got != s.want {
			t.Errorf("%s: the store holds %q, want %q", s.name, got, s.want)
		}
	}
}

// plainStore has none of a session store's optional methods.
type plainStore struct{ session.Store }

// fullStore records the calls of the optional methods.
type fullStore struct {
	session.Store
	calls []string
}

func (f *fullStore) DestroyOthers(_ context.Context, userID, except string) error {
	f.calls = append(f.calls, "others of "+userID+" but "+except)
	return nil
}

func (f *fullStore) CollectGarbage(context.Context) error {
	f.calls = append(f.calls, "garbage")
	return nil
}

// Around a store, the optional methods still reach it, and are no error for one without them.
func TestSessionKeeperPassesTheOptionalMethodsOn(t *testing.T) {
	full := &fullStore{}
	for _, store := range []session.Store{full, plainStore{}} {
		keeper := services.SessionKeeper{Store: store}
		if err := keeper.DestroyOthers(t.Context(), "u1", "s1"); err != nil {
			t.Error(err)
		}
		if err := keeper.CollectGarbage(t.Context()); err != nil {
			t.Error(err)
		}
	}
	if want := []string{"others of u1 but s1", "garbage"}; !slices.Equal(full.calls, want) {
		t.Errorf("the store got %q, want %q", full.calls, want)
	}
}
