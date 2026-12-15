package feature_test

import (
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/commands"
	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/tests"
)

// The console command that sets the owner's sign-in (decision W2-18e): the email as its argument,
// the password from stdin, never echoed.

const ownerPasswordPrompt = "The owner's password"

func setOwnerLogin(client *laraveltest.Client, email, password string) *laraveltest.CommandResult {
	return client.CommandArgs([]string{"user:owner-login", email}, laraveltest.Answer(ownerPasswordPrompt, password))
}

func loginOf(t *testing.T, client *laraveltest.Client, email string) models.User {
	t.Helper()
	user, err := db.Table("users").WhereEq("email", email).First[models.User](client.Context())
	if err != nil {
		t.Fatalf("the login %s: %v", email, err)
	}
	return user
}

func assertNotEchoed(t *testing.T, res *laraveltest.CommandResult, password string) {
	t.Helper()
	if strings.Contains(res.Stdout+res.Stderr, password) {
		t.Errorf("the command printed the password: stdout %q, stderr %q", res.Stdout, res.Stderr)
	}
}

func TestTheOwnerLoginCommandMakesASignInForTheOwner(t *testing.T) {
	if (&commands.OwnerLogin{}).Description() == "" {
		t.Error("the command has no description for its help")
	}
	client := tests.New(t)
	const words = "correct horse battery"
	res := setOwnerLogin(client, " Owner@Example.COM ", words).AssertSuccessful()
	assertNotEchoed(t, res, words)

	user := loginOf(t, client, "owner@example.com")
	if user.ActorID != domain.OwnerActorID().String() || user.Password == words || !hash.Check(words, user.Password) {
		t.Errorf("the login speaks as %s with a hash that checks %v", user.ActorID, hash.Check(words, user.Password))
	}
	browser := client.NewBrowser().WithoutRedirects()
	browser.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {words}}).AssertRedirect("/tasks")
	browser.Get("/tasks").AssertOK()
}

func TestTheOwnerLoginCommandReplacesTheOwnersLogin(t *testing.T) {
	client := tests.New(t)
	old := client.Create(factories.User, func(u *models.User) { u.Email = "old@example.com" })
	if err := db.Table("sessions").Insert(client.Context(), db.Values{
		"id": "old-session", "user_id": old.ID, "payload": "", "last_activity": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	setOwnerLogin(client, "owner@example.com", "the first password").AssertSuccessful()
	res := setOwnerLogin(client, "owner@example.com", "the second password").AssertSuccessful()
	res.AssertErrorOutputContains("Other owner logins removed: 0")

	client.AssertDatabaseMissing("users", db.Values{"email": "old@example.com"})
	client.AssertDatabaseMissing("sessions", db.Values{"id": "old-session"})
	user := loginOf(t, client, "owner@example.com")
	if hash.Check("the first password", user.Password) || !hash.Check("the second password", user.Password) {
		t.Error("the second run did not replace the password")
	}
	owners, err := db.Table("users").WhereEq("actor_id", domain.OwnerActorID().String()).Count(client.Context())
	if err != nil || owners != 1 {
		t.Errorf("owner logins: %d (%v), want 1", owners, err)
	}
}

func TestTheOwnerLoginCommandRefusesAnotherActorsLogin(t *testing.T) {
	client := tests.New(t)
	actor := blindActor(t, client).ID.String()
	other := client.Create(factories.User, func(u *models.User) { u.Email = "agent@example.com"; u.ActorID = actor })

	res := setOwnerLogin(client, "agent@example.com", "a long enough password").AssertFailed()
	res.AssertErrorOutputContains(commands.ErrNotOwnersLogin.Error())
	if user := loginOf(t, client, "agent@example.com"); user.Password != other.Password || user.ActorID != actor {
		t.Error("the refused run changed the other actor's login")
	}
}

func TestTheOwnerLoginCommandRefusesAnEmptyOrShortPasswordAndABadEmail(t *testing.T) {
	client := tests.New(t)
	setOwnerLogin(client, "owner@example.com", "").AssertFailed()
	res := setOwnerLogin(client, "owner@example.com", "tiny-pw").AssertFailed()
	res.AssertErrorOutputContains(commands.ErrPasswordLength.Error())
	assertNotEchoed(t, res, "tiny-pw")
	setOwnerLogin(client, "owner@example.com", strings.Repeat("x", hash.MaxBytes+1)).AssertFailed()
	client.CommandArgs([]string{"user:owner-login", "Owner <owner@example.com>"}).AssertFailed().
		AssertErrorOutputContains(commands.ErrNotAnEmail.Error())
	client.AssertDatabaseMissing("users", db.Values{"email": "owner@example.com"})
}

// A pipe is read as the password's line, as in `ergon user:owner-login me@example.com < file`.
func TestTheOwnerLoginCommandReadsThePasswordFromAPipe(t *testing.T) {
	client := tests.New(t)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin := os.Stdin
	os.Stdin = read
	t.Cleanup(func() { os.Stdin = stdin; _ = read.Close() })
	if _, err := write.WriteString("piped password 1\n"); err != nil {
		t.Fatal(err)
	}
	_ = write.Close()

	client.CommandArgs([]string{"user:owner-login", "owner@example.com"}).AssertSuccessful()
	if user := loginOf(t, client, "owner@example.com"); !hash.Check("piped password 1", user.Password) {
		t.Error("the piped password is not the login's")
	}
}
