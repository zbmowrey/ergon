// Package models holds the database models of the Laravel shell.
package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

// User is a person who signs in to the dashboard.
type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// AuthIdentifier is the user's id as the session stores it.
func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

// AuthPassword is the user's password hash.
func (u User) AuthPassword() string {
	return u.Password
}

// AuthRememberToken is the remember-me token, or "" when there is none.
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// CurrentUser is the signed-in user of the request context, or nil.
func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
