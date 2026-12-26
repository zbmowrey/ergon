package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"go.laravel.com/config"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// EnvApprovalPasskey is the setting that makes approvals and risky answers need the owner's passkey
// (02#11.1): on or off, off when unset or empty.
const EnvApprovalPasskey = "ERGON_APPROVAL_PASSKEY" //nolint:gosec // G101: a variable's name, no secret

// ErrApprovalPasskey is returned for a value of EnvApprovalPasskey that is neither on nor off: a typing
// mistake must not leave the protection off unseen.
var ErrApprovalPasskey = errors.New(EnvApprovalPasskey + " must be on or off")

// withPasskeys sets the ports' passkey policy from the environment.
func withPasskeys(p ops.Ports, env *config.Env) (ops.Ports, error) {
	p.PasskeyParty = relyingParty(env.String("APP_URL", ""))
	switch v := env.String(EnvApprovalPasskey, "off"); v {
	case "on":
		p.PasskeyRequired = true
	case "off", "":
	default:
		return p, fmt.Errorf("%w, not %q", ErrApprovalPasskey, v)
	}
	return p, nil
}

// relyingParty is the site of APP_URL as passkeys know it: the host and the origin. It is empty when
// browsers would make no passkey there: no https (but for localhost), or an address with no name.
func relyingParty(appURL string) domain.RelyingParty {
	u, err := url.Parse(appURL)
	if err != nil {
		return domain.RelyingParty{}
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = "" // a browser's origin leaves its scheme's own port out
	}
	if host == "" || net.ParseIP(host) != nil || (u.Scheme != "https" && (u.Scheme != "http" || host != "localhost")) {
		return domain.RelyingParty{}
	}
	origin := u.Scheme + "://" + host
	if port != "" {
		origin += ":" + port
	}
	return domain.RelyingParty{ID: host, Origin: origin}
}

// WithPasskey is caller with the passkey's answer a page's form sent, as lib/passkey.ts writes it: JSON
// with the four parts in base64. An empty field is no passkey, which the core refuses where it needs one.
func WithPasskey(caller domain.Caller, field string) (domain.Caller, error) {
	if field == "" {
		return caller, nil
	}
	var a struct {
		ID         []byte `json:"id"`
		ClientData []byte `json:"client_data"`
		AuthData   []byte `json:"auth_data"`
		Signature  []byte `json:"signature"`
	}
	if json.Unmarshal([]byte(field), &a) != nil {
		return caller, domain.PasskeyRefused("the browser's answer cannot be read")
	}
	caller.Passkey = &domain.PasskeyAssertion{CredentialID: a.ID, ClientData: a.ClientData, AuthData: a.AuthData, Signature: a.Signature}
	return caller, nil
}

// PasskeyPrompt answers the browser's request for a challenge: the prompt, or the refusal in words
// under problem. ok is false for any other error.
func PasskeyPrompt(p ops.PasskeyPrompt, err error) (map[string]any, bool) {
	if err != nil {
		problem, ok := Problem(err)
		return map[string]any{"problem": problem}, ok
	}
	return map[string]any{"challenge": p.Challenge, "site": p.PartyID, "keys": p.Credentials}, true
}
