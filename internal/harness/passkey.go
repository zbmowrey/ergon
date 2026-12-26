package harness

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// PasskeySite is the site a test core's passkeys are made for.
func PasskeySite() domain.RelyingParty {
	return domain.RelyingParty{ID: "ergon.test", Origin: "https://ergon.test"}
}

// PasskeyOn switches the setting on: approvals and risky answers need the owner's passkey (02#11.1).
func PasskeyOn(p *ops.Ports) { p.PasskeyRequired, p.PasskeyParty = true, PasskeySite() }

// Authenticator is a device with one passkey, in software: it signs what a browser would. A test
// changes its fields to make a wrong answer.
type Authenticator struct {
	Site   domain.RelyingParty
	ID     []byte
	Count  uint32
	Flags  byte // user present 0x01, user verified 0x04
	Cross  bool // the statement says it was made in a frame of another site
	Kind   string
	signer *ecdsa.PrivateKey
}

// NewAuthenticator makes a device with a fresh key for site.
func NewAuthenticator(t testing.TB, site domain.RelyingParty) *Authenticator {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &Authenticator{Site: site, ID: []byte(rand.Text()), Flags: 0x05, signer: k}
}

func (a *Authenticator) client(kind string, challenge []byte) []byte {
	if a.Kind != "" {
		kind = a.Kind
	}
	b, _ := json.Marshal(map[string]any{ //nolint:errchkjson // plain strings always encode
		"type": kind, "challenge": base64.RawURLEncoding.EncodeToString(challenge), "origin": a.Site.Origin, "crossOrigin": a.Cross,
	})
	return b
}

func (a *Authenticator) data(flags byte) []byte {
	site := sha256.Sum256([]byte(a.Site.ID))
	return binary.BigEndian.AppendUint32(append(site[:], flags), a.Count)
}

// Sign answers a decision's challenge.
func (a *Authenticator) Sign(t testing.TB, challenge []byte) *domain.PasskeyAssertion {
	t.Helper()
	out := &domain.PasskeyAssertion{CredentialID: a.ID, ClientData: a.client("webauthn.get", challenge), AuthData: a.data(a.Flags)}
	client := sha256.Sum256(out.ClientData)
	digest := sha256.Sum256(append(append([]byte{}, out.AuthData...), client[:]...))
	var err error
	if out.Signature, err = ecdsa.SignASN1(rand.Reader, a.signer, digest[:]); err != nil {
		t.Fatal(err)
	}
	return out
}

// Register answers the challenge for a new passkey.
func (a *Authenticator) Register(t testing.TB, code, name string, challenge []byte) domain.PasskeyRegistration {
	t.Helper()
	spki, err := x509.MarshalPKIXPublicKey(&a.signer.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	auth := append(a.data(a.Flags|0x40), make([]byte, 16)...)
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(a.ID))) //nolint:gosec // a short test id
	return domain.PasskeyRegistration{
		Code: code, Name: name, ClientData: a.client("webauthn.create", challenge), AuthData: append(auth, a.ID...), PublicKey: spki,
	}
}
