package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// S-14, only the owner's session may listen (docs/requirements/system.md; 06#5.2; decisions
// W2-18a, W2-18d), against /broadcasting/auth with no socket server.

func TestS14_AC1_TheOwnersSessionMayListenToTheInstanceAndATask(t *testing.T) {
	client := tests.New(t, laraveltest.Env(reverbNowhere()))
	task := fileTask(t, client)
	user := client.Create(factories.User)
	signedIn(t, client, &user)

	for _, channel := range []string{"private-ergon.instance", "private-ergon.task." + task} {
		if got := authorize(client, channel); got != 200 {
			t.Errorf("the owner's session on %s: got %d, want 200", channel, got)
		}
	}
}

func TestS14_AC2_NoSessionAnExpiredOneOrABearerTokenIsRefused(t *testing.T) {
	client := tests.New(t, laraveltest.Env(reverbNowhere()))
	ctx := client.Context()
	task := fileTask(t, client)
	issued, err := services.From(ctx).Core.IssueCredential(ctx, ownerCaller, ops.CredentialIssueInput{
		Credential: domain.CredentialIssue{
			Actor: domain.OwnerHandle, Name: "s14-ac2-" + client.Now().Format("150405.000000"), Scopes: []domain.Capability{domain.CapRead},
		},
	})
	if err != nil {
		t.Fatalf("credential.issue: %v", err)
	}
	// The core commits outside the test's transaction: the token goes with the test, so the owner
	// holds none for the acceptance suite's bootstrap on the same database (decision W2-14e).
	defer func() {
		in := ops.CredentialRevokeInput{ID: issued.Credential.ID, Reason: "the test ended"}
		if _, err := services.From(ctx).Core.RevokeCredential(ctx, ownerCaller, in); err != nil {
			t.Errorf("credential.revoke: %v", err)
		}
	}()
	blind := blindActor(t, client).ID.String()
	owner := client.Create(factories.User)
	unread := client.Create(factories.User, func(u *models.User) { u.ActorID = blind })

	for _, channel := range []string{"private-ergon.instance", "private-ergon.task." + task} {
		if got := authorize(client.NewBrowser(), channel); got != 403 {
			t.Errorf("no session on %s: got %d, want 403", channel, got)
		}
		if got := authorize(client.NewBrowser().WithToken(issued.Secret), channel); got != 403 {
			t.Errorf("the owner's own bearer token on %s: got %d, want 403", channel, got)
		}
		if got := authorize(client.ActingAs(&unread), channel); got != 403 {
			t.Errorf("a session whose actor lacks read on %s: got %d, want 403", channel, got)
		}
	}

	// A session idle past its lifetime has ended.
	browser := client.NewBrowser()
	signedIn(t, browser, &owner)
	if got := authorize(browser, "private-ergon.instance"); got != 200 {
		t.Fatalf("a fresh session: got %d, want 200", got)
	}
	browser.Travel(config.From(ctx).Session.Lifetime + time.Minute)
	if got := authorize(browser, "private-ergon.instance"); got != 403 {
		t.Errorf("an expired session: got %d, want 403", got)
	}
}

// Reverb refuses every client event (06#3): whatever the environment asks, every application
// Ergon serves accepts client events from no connection, and the page never sends one.
func TestS14_AC3_ClientEventsAreRefused(t *testing.T) {
	env := reverbNowhere()
	env["REVERB_APP_ACCEPT_CLIENT_EVENTS_FROM"] = "all"
	client := tests.New(t, laraveltest.Env(env))

	apps := config.From(client.Context()).Reverb.Apps
	if len(apps) == 0 {
		t.Fatal("no Reverb application configured")
	}
	for _, app := range apps {
		if app.ClientEvents != config.ClientEventsFromNone {
			t.Errorf("Reverb application %s accepts client events (%v); want none", app.ID, app.ClientEvents)
		}
	}
}
