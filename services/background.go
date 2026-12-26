package services

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

// BackgroundHeader marks a read the page makes on its own, such as a live reload
// (resources/js/lib/background.ts sends it).
const BackgroundHeader = "X-Ergon-Background"

// channelAuth is where the socket asks to join a private channel; it changes no session either.
const channelAuth = "/broadcasting/auth"

type backgroundKey struct{}

// BackgroundReads marks the requests that must leave the session as it is, for SessionKeeper. It
// runs outside the session middleware.
type BackgroundReads struct{}

// Handle marks a background read and passes every request on.
func (BackgroundReads) Handle(r *web.Request, next web.Next) *web.Response {
	reads := r.Method == http.MethodGet && r.Header.Get(BackgroundHeader) != ""
	if reads || r.URL.Path == channelAuth {
		r = r.WithContext(context.WithValue(r.Context(), backgroundKey{}, true))
	}
	return next(r)
}

// SessionKeeper is a session store that a background read cannot change. Every request saves the
// whole session, so a live reload beside a form would use up the form's refusal, or write the
// session back as it was before it; the form would then look saved. Such a read only marks the
// session as in use, so an open page still keeps its owner signed in.
type SessionKeeper struct {
	session.Store
	// Table is the sessions table when the store is the application's own database, or "".
	Table string
}

// Write saves the session, or for a background read of a signed-in one only its last use. A guest's
// read is saved in full: it keeps the page to return to after signing in.
func (k SessionKeeper) Write(ctx context.Context, id string, payload []byte, write session.Write) error {
	if background, _ := ctx.Value(backgroundKey{}).(bool); !background || !write.Existing || write.UserID == "" {
		return k.Store.Write(ctx, id, payload, write)
	}
	if k.Table != "" {
		_, err := db.Table(k.Table).Where("id", "=", id).Update(ctx, db.Values{"last_activity": time.Now()})
		return err
	}
	// The other stores cannot mark a session alone: write back what they hold now.
	now, err := k.Read(ctx, id)
	if err != nil || now == nil {
		return err
	}
	return k.Store.Write(ctx, id, now, write)
}

// DestroyOthers passes on to a store that knows its users' sessions.
func (k SessionKeeper) DestroyOthers(ctx context.Context, userID, except string) error {
	if s, ok := k.Store.(session.UserSessions); ok {
		return s.DestroyOthers(ctx, userID, except)
	}
	return nil
}

// CollectGarbage passes on to a store that needs it.
func (k SessionKeeper) CollectGarbage(ctx context.Context) error {
	if s, ok := k.Store.(session.GarbageCollector); ok {
		return s.CollectGarbage(ctx)
	}
	return nil
}
