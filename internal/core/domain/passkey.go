package domain

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// The owner's passkey for risky requests (02#11.1, decision ERG-2543): a WebAuthn key, made on the
// console's word, that signs one decision on one request. This file is the pure part: what a
// challenge covers and what makes a signature good. Only ES256 is taken: every platform
// authenticator offers it, and one algorithm is one thing to get right.

// PasskeyTTL is how long a challenge for a decision may be answered. It bounds how long a request
// waits for the fingerprint; it is not what makes the approval safe, the binding is.
const PasskeyTTL = 3 * time.Minute

// EnrolmentTTL is how long the console's code for a new passkey may be used.
const EnrolmentTTL = 10 * time.Minute

// What the console and the enrolment page do to the owner's passkeys, as the events name it. An
// enrolment's challenge carries the first; a decision's carries its operation's name.
const (
	OpPasskeyEnrol    = "passkey.enrol"    //nolint:gosec // G101: an operation's name, no secret
	OpPasskeyRegister = "passkey.register" //nolint:gosec // G101: an operation's name, no secret
	OpPasskeyRemove   = "passkey.remove"
)

// PasskeyEvent records op on the owner's passkeys: k as it was (nil for a new one) and as it is, or no
// change for a new enrolment code.
func PasskeyEvent(op string, before, k *Passkey) *Event {
	e := &Event{Action: op, Entity: EntityActor, EntityID: OwnerActorID()}
	values := func(k *Passkey) row {
		r := row{names: []string{"passkey"}, values: map[string]any{"passkey": nil}}
		if k != nil && k.RemovedAt == nil {
			r.values["passkey"] = k.Name + " (" + k.ID.String() + ")"
		}
		return r
	}
	was := values(before)
	e.Changes = rowChanges(&was, values(k))
	return e
}

// RelyingParty is the site a passkey is made for: its host, and the one origin its pages have.
type RelyingParty struct{ ID, Origin string }

// Passkey is one of the owner's keys. PublicKey is the point on P-256, uncompressed.
type Passkey struct {
	ID           uuid.UUID
	Name         string
	CredentialID []byte
	PublicKey    []byte
	SignCount    int64
	CreatedAt    time.Time
	LastUsedAt   *time.Time
	RemovedAt    *time.Time
}

// PasskeyChallenge is one challenge Ergon gave out, used at most once: for a decision (Op the
// operation, Entity the task or question) or for a new passkey (OpPasskeyEnrol). It stays as the
// record of which passkey decided what.
type PasskeyChallenge struct {
	Challenge []byte
	Nonce     []byte
	Op        string
	Entity    *uuid.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
	PasskeyID *uuid.UUID
}

// Live reports whether the challenge may still be answered at now.
func (c *PasskeyChallenge) Live(now time.Time) bool {
	return c.UsedAt == nil && now.Before(c.ExpiresAt)
}

// PasskeyAssertion is what the browser answers a decision's challenge with, as it came.
type PasskeyAssertion struct{ CredentialID, ClientData, AuthData, Signature []byte }

// PasskeyRegistration is what the browser answers the console's code with: PublicKey is the DER form
// (SubjectPublicKeyInfo) of the browser's getPublicKey.
type PasskeyRegistration struct {
	Code, Name                      string
	ClientData, AuthData, PublicKey []byte
}

// ApprovalIntent is everything one signature approves: the operation, the request as it stood (a
// task's version, or a question with its words and its answers so far) and the decision in full.
type ApprovalIntent struct {
	Op       string    `json:"op"`
	Entity   uuid.UUID `json:"entity"`
	Revision int64     `json:"revision"`
	Request  any       `json:"request"`
	Decision any       `json:"decision"`
}

// ApprovalChallenge is the challenge for intent: a hash over the nonce and the whole intent, so a
// signature made for one request or decision fits no other.
func ApprovalChallenge(nonce []byte, intent ApprovalIntent) ([]byte, error) {
	b, err := json.Marshal(intent)
	if err != nil {
		return nil, fmt.Errorf("domain: an approval has no JSON form: %w", err)
	}
	digest := sha256.Sum256(b)
	return passkeyHash("ergon approval v1", nonce, digest[:]), nil
}

// EnrolmentChallenge is the challenge a new passkey answers: a hash of the console's code, so the
// code itself is stored nowhere. Case, spaces and dashes in a typed code do not matter.
func EnrolmentChallenge(code string) []byte {
	code = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
	return passkeyHash("ergon passkey enrolment v1", []byte(code))
}

func passkeyHash(purpose string, parts ...[]byte) []byte {
	h := sha256.New()
	h.Write([]byte(purpose))
	for _, p := range parts {
		h.Write([]byte{0})
		h.Write(p)
	}
	return h.Sum(nil)
}

// The bits of the authenticator's flags byte that Ergon reads.
const (
	flagUserPresent  = 0x01
	flagUserVerified = 0x04
	flagHasKey       = 0x40
)

// The layout of authenticator data: the site's hash, the flags, the counter, then for a new key 16
// bytes of model, the key id's length and the key id.
const (
	authFlags   = 32
	authCounter = 33
	authHeader  = 37
	authKeyLen  = authHeader + 16
	authKeyID   = authKeyLen + 2
)

// p256SPKI is what comes before the point in the DER form of every P-256 public key.
var p256SPKI = []byte{ //nolint:gochecknoglobals // a constant; Go has no constant slices
	0x30, 0x59, 0x30, 0x13, 0x06, 0x07, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x02, 0x01,
	0x06, 0x08, 0x2a, 0x86, 0x48, 0xce, 0x3d, 0x03, 0x01, 0x07, 0x03, 0x42, 0x00,
}

// PasskeyRefused is the refusal of a passkey's answer: 403 forbidden with what is wrong.
func PasskeyRefused(why string) error {
	return &RefusalError{Code: CodeForbidden, Detail: "the passkey was not accepted: " + why}
}

// clientData is the part of the browser's signed statement that Ergon reads.
type clientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

// SignedChallenge is the challenge the browser's statement says it answers.
func SignedChallenge(raw []byte) ([]byte, error) {
	var d clientData
	if json.Unmarshal(raw, &d) != nil {
		return nil, PasskeyRefused("the browser's statement cannot be read")
	}
	c, err := base64.RawURLEncoding.DecodeString(d.Challenge)
	if err != nil || len(c) != sha256.Size {
		return nil, PasskeyRefused("its challenge cannot be read")
	}
	return c, nil
}

// check is what a new key's answer and a decision's share: the browser's statement is of this kind,
// for this challenge, from this site's own page; and the authenticator saw the owner and verified
// them (a fingerprint, or what the device takes in its place).
func (p RelyingParty) check(kind string, raw, auth, challenge []byte) error {
	signed, err := SignedChallenge(raw)
	if err != nil {
		return err
	}
	var d clientData
	_ = json.Unmarshal(raw, &d) // SignedChallenge read it
	site := sha256.Sum256([]byte(p.ID))
	switch {
	case d.Type != kind:
		return PasskeyRefused("it was made for something else than this")
	case !bytes.Equal(signed, challenge):
		return PasskeyRefused("it was made for another request or another decision")
	case d.Origin != p.Origin || d.CrossOrigin:
		return PasskeyRefused("it was made on another site")
	case len(auth) < authHeader || !bytes.Equal(auth[:len(site)], site[:]):
		return PasskeyRefused("it is for another site")
	case auth[authFlags]&flagUserPresent == 0 || auth[authFlags]&flagUserVerified == 0:
		return PasskeyRefused("the device did not verify who used it")
	}
	return nil
}

// CheckAssertion checks a's signature by k over challenge and returns the key's new counter. A
// counter that is used and does not go up means a copied key (WebAuthn 7.2, step 22).
func (p RelyingParty) CheckAssertion(k Passkey, a PasskeyAssertion, challenge []byte) (int64, error) {
	if err := p.check("webauthn.get", a.ClientData, a.AuthData, challenge); err != nil {
		return 0, err
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), k.PublicKey)
	if err != nil {
		return 0, fmt.Errorf("domain: the stored key of passkey %s: %w", k.ID, err)
	}
	client := sha256.Sum256(a.ClientData)
	digest := sha256.Sum256(slices.Concat(a.AuthData, client[:]))
	if !ecdsa.VerifyASN1(pub, digest[:], a.Signature) {
		return 0, PasskeyRefused("its signature is wrong")
	}
	count := int64(binary.BigEndian.Uint32(a.AuthData[authCounter:]))
	if (count != 0 || k.SignCount != 0) && count <= k.SignCount {
		return 0, PasskeyRefused("its counter went back, so the key may have been copied")
	}
	return count, nil
}

// CheckRegistration checks a new key's answer to challenge and returns the key, without its id and
// time. No attestation is asked for: the console's code is what says the key is the owner's.
func (p RelyingParty) CheckRegistration(r PasskeyRegistration, challenge []byte) (Passkey, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > SessionMax || strings.ContainsAny(name, "\r\n") {
		return Passkey{}, PasskeyRefused("it needs a name, one line of at most 200 characters")
	}
	if err := p.check("webauthn.create", r.ClientData, r.AuthData, challenge); err != nil {
		return Passkey{}, err
	}
	id, err := newKeyID(r.AuthData)
	if err != nil {
		return Passkey{}, err
	}
	point, ok := bytes.CutPrefix(r.PublicKey, p256SPKI)
	if ok {
		_, err = ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	}
	if !ok || err != nil {
		return Passkey{}, PasskeyRefused("its public key is not an ES256 key")
	}
	return Passkey{
		Name: name, CredentialID: id, PublicKey: slices.Clone(point),
		SignCount: int64(binary.BigEndian.Uint32(r.AuthData[authCounter:])),
	}, nil
}

func newKeyID(auth []byte) ([]byte, error) {
	if auth[authFlags]&flagHasKey == 0 || len(auth) < authKeyID {
		return nil, PasskeyRefused("it holds no new key")
	}
	n := int(binary.BigEndian.Uint16(auth[authKeyLen:]))
	if n == 0 || n > 1023 || len(auth) < authKeyID+n { // 1023 bytes is WebAuthn's own limit
		return nil, PasskeyRefused("its key id cannot be read")
	}
	return slices.Clone(auth[authKeyID : authKeyID+n]), nil
}

// ErrNoRelyingParty is returned when passkeys are used on an instance with no address of its own.
var ErrNoRelyingParty = errors.New("passkeys need APP_URL: an https address with a host name (http only on localhost)")
