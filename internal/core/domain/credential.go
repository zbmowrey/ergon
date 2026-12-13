package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"hash/crc32"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Credential is a bearer token that belongs to one actor (docs/04-api.md section 3.1). Ergon keeps
// only the SHA-256 of its secret; the secret is shown once, in the answer that issues it. A
// credential is never deleted: revoking it sets RevokedAt.
type Credential struct {
	ID           uuid.UUID
	Actor        uuid.UUID
	Name         string
	Scopes       []Capability // in the enum's order, no duplicates
	Prefix       string       // the secret's first PrefixLen characters, to recognise it in a list
	SecretHash   string       // hex SHA-256 of the secret; never on the wire or in an event
	CreatedAt    time.Time
	CreatedBy    uuid.UUID
	ExpiresAt    time.Time
	LastUsedAt   *time.Time
	RevokedAt    *time.Time
	RevokedBy    *uuid.UUID
	RevokeReason *string
}

// The token format (API-04): "ergon_", 43 characters of base64url (32 random bytes), "_" and a
// 6-character base62 CRC32 of those 43 characters. The fixed prefix lets secret scanners find a
// leaked token; the checksum refuses a mistyped one without a lookup.
const (
	secretMark     = "ergon_"
	secretBodyLen  = 43
	secretCheckLen = 6
	// SecretLen is the length of every secret.
	SecretLen = len(secretMark) + secretBodyLen + 1 + secretCheckLen
	// PrefixLen is how much of a secret a credential keeps in clear (04#3.1).
	PrefixLen = 12
)

// The lifetimes of a credential (API-05): 180 days unless the issuer says, at most 400.
const (
	CredentialDefaultLife = 180 * 24 * time.Hour
	CredentialMaxLife     = 400 * 24 * time.Hour
)

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// NewSecret is the token made of 32 random bytes.
func NewSecret(random [32]byte) string {
	body := base64.RawURLEncoding.EncodeToString(random[:])
	return secretMark + body + "_" + checksum(body)
}

// SecretWellFormed says whether s has the token format and its checksum holds.
func SecretWellFormed(s string) bool {
	if len(s) != SecretLen || !strings.HasPrefix(s, secretMark) || s[SecretLen-secretCheckLen-1] != '_' {
		return false
	}
	body := s[len(secretMark) : len(secretMark)+secretBodyLen]
	if _, err := base64.RawURLEncoding.DecodeString(body); err != nil {
		return false
	}
	return s[SecretLen-secretCheckLen:] == checksum(body)
}

// SecretHash is the hex SHA-256 of a secret: what a credential stores and a lookup compares.
func SecretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func checksum(body string) string {
	n := crc32.ChecksumIEEE([]byte(body))
	out := make([]byte, secretCheckLen)
	for i := secretCheckLen - 1; i >= 0; i-- {
		out[i] = base62[n%62]
		n /= 62
	}
	return string(out)
}

// CredentialIssue is what credential.issue takes (02#16.2): the actor by handle, a name, the
// scopes, and when it expires (nil: CredentialDefaultLife after issue).
type CredentialIssue struct {
	Actor     string       `json:"actor"`
	Name      string       `json:"name"`
	Scopes    []Capability `json:"scopes"`
	ExpiresAt *time.Time   `json:"expires_at,omitempty"`
}

// CheckCredentialIssue is the pure validation of credential.issue's input: an actor handle, a
// name of one line, and at least one scope, each a capability.
func CheckCredentialIssue(in CredentialIssue) error {
	var p problems
	if !SlugValid(in.Actor) {
		p.add("actor", bad(FieldMalformed, "must be an actor's handle"))
	}
	p.add(fieldName, lineProblem(&in.Name, TitleMax))
	switch {
	case len(in.Scopes) == 0:
		p.add("scopes", bad(FieldRequired, "must hold at least one capability"))
	case slices.ContainsFunc(in.Scopes, func(c Capability) bool { return !slices.Contains(AllCapabilities(), c) }):
		p.add("scopes", bad(FieldNotAllowed, "holds a value that is not a capability"))
	}
	return p.refusal("credential")
}

// Issue is what the core brings to a new credential: its id, its secret, who issues it and when.
type Issue struct {
	ID     uuid.UUID
	Secret string
	By     uuid.UUID
	At     time.Time
}

// IssueCredential makes the credential a checked credential.issue asks for, for actor a, with
// the secret's hash. It refuses a credential for the system actor (A-4) or a disabled actor, a
// scope the actor lacks (04#3.2), and an expiry that is past or more than CredentialMaxLife away.
func IssueCredential(a Actor, in CredentialIssue, is Issue) (Credential, error) {
	now := is.At
	switch {
	case a.Kind == ActorSystem:
		return Credential{}, invalid("actor", "no credential can be issued for the system actor (A-4)")
	case a.DisabledAt != nil:
		return Credential{}, invalid("actor", a.Handle+" is disabled")
	}
	for _, s := range in.Scopes {
		if !a.Can(s) {
			return Credential{}, invalid("scopes", "holds "+string(s)+", which "+a.Handle+" lacks")
		}
	}
	expires := now.Add(CredentialDefaultLife)
	if in.ExpiresAt != nil {
		expires = StorageTime(*in.ExpiresAt)
	}
	if !expires.After(now) || expires.Sub(now) > CredentialMaxLife {
		return Credential{}, invalid("expires_at", "must be in the future and at most 400 days away (API-05)")
	}
	return Credential{
		ID: is.ID, Actor: a.ID, Name: in.Name, Scopes: capabilitySet(in.Scopes), Prefix: is.Secret[:PrefixLen],
		SecretHash: SecretHash(is.Secret), CreatedAt: now, CreatedBy: is.By, ExpiresAt: expires,
	}, nil
}

// Live says whether c is accepted at now: not revoked and not expired.
func (c Credential) Live(now time.Time) bool {
	return c.RevokedAt == nil && now.Before(c.ExpiresAt)
}

// RevokeCredential sets revoked_at, revoked_by and the reason on c, and reports whether it
// changed: a revoked credential stays as it was (E-2).
func RevokeCredential(c Credential, by uuid.UUID, reason string, now time.Time) (Credential, bool) {
	if c.RevokedAt != nil {
		return c, false
	}
	c.RevokedAt, c.RevokedBy, c.RevokeReason = &now, &by, &reason
	return c, true
}

// Identity is who a bearer token speaks as: its actor, and the credential with its scopes (the
// environment's smoke token has none: Credential is uuid.Nil and Scopes nil; P2-h).
type Identity struct {
	Actor      uuid.UUID
	Credential uuid.UUID
	Scopes     []Capability
}

// NotAuthenticatedError answers a bearer token that speaks for no one: missing, malformed, unknown,
// expired or revoked, or of a disabled actor. Each has its own detail and all share one code, so a
// probe learns nothing (S-02 criterion 5; 04#3.1).
type NotAuthenticatedError struct {
	Detail string
}

func (e *NotAuthenticatedError) Error() string { return "unauthenticated: " + e.Detail }

// EffectiveCapabilities is what a call with a credential of scopes may do for actor a: the
// capabilities both hold (04#3.2), so narrowing an actor narrows its tokens at once.
func EffectiveCapabilities(a Actor, scopes []Capability) []Capability {
	out := []Capability{}
	for _, c := range a.Capabilities {
		if slices.Contains(scopes, c) {
			out = append(out, c)
		}
	}
	return out
}

// CredentialChanges is what an event about a credential records (E-1): the fields that differ,
// never the secret or its hash (04#3.1).
func CredentialChanges(before *Credential, after Credential) []Change {
	if before == nil {
		return rowChanges(nil, credentialRow(after))
	}
	b := credentialRow(*before)
	return rowChanges(&b, credentialRow(after))
}

func credentialRow(c Credential) row {
	scopes := make([]string, 0, len(c.Scopes))
	for _, s := range c.Scopes {
		scopes = append(scopes, string(s))
	}
	return row{
		names: []string{"actor", fieldName, "scopes", "prefix", "expires_at", "revoked_at", "revoked_by", "revoke_reason"},
		values: map[string]any{
			"actor": c.Actor.String(), fieldName: c.Name, "scopes": scopes, "prefix": c.Prefix, "expires_at": c.ExpiresAt,
			"revoked_at": optional(c.RevokedAt), "revoked_by": optional(c.RevokedBy), "revoke_reason": optional(c.RevokeReason),
		},
	}
}
