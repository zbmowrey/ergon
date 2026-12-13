// Package models holds the database models of the Laravel shell.
package models

import (
	"strconv"
	"time"
)

// User is a person who signs in to the dashboard.
type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	// ActorID is the actor the user signs in as (SP-10): the owner, unless set (decision W2-18a).
	ActorID   string    `json:"-" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
