package commands

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/models"
)

// MinPasswordChars is the shortest password the owner's login takes (decision W2-18e).
const MinPasswordChars = 12

var (
	// ErrNotAnEmail is returned for an email argument that is not a bare address.
	ErrNotAnEmail = errors.New("the email is not an address")
	// ErrPasswordLength is returned for a password shorter than MinPasswordChars or longer than bcrypt takes.
	ErrPasswordLength = fmt.Errorf("the password needs %d characters to %d bytes", MinPasswordChars, hash.MaxBytes)
	// ErrNotOwnersLogin is returned when the email is another actor's login.
	ErrNotOwnersLogin = errors.New("that email signs in as another actor, not the owner")
)

// OwnerLogin sets the owner's sign-in: the email from the command line, the password from stdin
// (a hidden prompt on a terminal, the first line of a pipe), never from the arguments, and never
// printed (decision W2-18e). The owner keeps one login: other logins tied to the owner are removed,
// and every session of the owner's logins ends.
type OwnerLogin struct{}

// Name is the command name used on the console.
func (*OwnerLogin) Name() string { return "user:owner-login" }

// Description is the one-line help of the command.
func (*OwnerLogin) Description() string {
	return "Set the owner's sign-in email, with the password read from stdin"
}

// Arguments names the one argument: the email the owner signs in with.
func (*OwnerLogin) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The email the owner signs in with", Required: true}}
}

// Run reads the password, hashes it and makes it the owner's one login.
func (*OwnerLogin) Run(ctx context.Context, c *console.Console) error {
	email, err := loginEmail(c.Args[0])
	if err != nil {
		return err
	}
	if c.Input == nil {
		c.Input = os.Stdin
	}
	password, err := c.Secret(ctx, "The owner's password", console.Required())
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(password) < MinPasswordChars {
		return ErrPasswordLength
	}
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return errors.Join(ErrPasswordLength, err)
	}

	removed, err := db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		return setOwnerLogin(ctx, email, hashed)
	})
	if err != nil {
		return err
	}
	c.Successf("The owner signs in as %s. Other owner logins removed: %d. The owner's sessions are ended.", email, removed)
	return nil
}

// loginEmail lowercases the address, as the sign-in form does, and refuses anything but a bare one.
func loginEmail(arg string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(arg))
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		return "", ErrNotAnEmail
	}
	return email, nil
}

// setOwnerLogin saves the login, ends the sessions of every owner login and removes the others.
// It returns how many other logins it removed.
func setOwnerLogin(ctx context.Context, email, hashed string) (int64, error) {
	now := date.Now(ctx)
	user, err := db.Table("users").WhereEq("email", email).First[models.User](ctx)
	if db.IsNotFound(err) {
		err = db.Table("users").Insert(ctx, db.Values{
			"name": "Owner", "email": email, "password": hashed, "actor_id": ownerID(),
			"email_verified_at": now, "created_at": now, "updated_at": now,
		})
	} else if err == nil {
		err = replacePassword(ctx, user, hashed)
	}
	if err != nil {
		return 0, err
	}

	owners := db.Table("users").WhereEq("actor_id", ownerID())
	_, ended := db.Table("sessions").WhereIn("user_id", owners.Select("id")).Delete(ctx)
	removed, err := owners.Where("email", "<>", email).Delete(ctx)
	return removed, errors.Join(ended, err)
}

// replacePassword sets a new password on the owner's login and drops its remember token; another
// actor's login is refused.
func replacePassword(ctx context.Context, user models.User, hashed string) error {
	if user.ActorID != ownerID() {
		return ErrNotOwnersLogin
	}
	_, err := db.Table("users").WhereEq("id", user.ID).Update(ctx, db.Values{
		"password": hashed, "remember_token": nil, "updated_at": date.Now(ctx),
	})
	return err
}

func ownerID() string { return domain.OwnerActorID().String() }
