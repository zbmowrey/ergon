package services

import (
	"errors"
	"testing"

	"go.laravel.com/config"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// ERGON_APPROVAL_PASSKEY is off unless it says on, and a typing mistake stops the start (02#11.1).
func TestTheApprovalPasskeySettingIsOnOrOff(t *testing.T) {
	for value, want := range map[string]bool{"on": true, "off": false, "": false} {
		env := config.NewEnv(map[string]string{EnvApprovalPasskey: value, "APP_URL": "https://ergon.example"})
		p, err := withPasskeys(ops.Ports{}, env)
		if err != nil || p.PasskeyRequired != want || p.PasskeyParty.ID != "ergon.example" {
			t.Errorf("%q: required %v, party %+v, %v", value, p.PasskeyRequired, p.PasskeyParty, err)
		}
	}
	mistyped := config.NewEnv(map[string]string{EnvApprovalPasskey: "On please"})
	if _, err := withPasskeys(ops.Ports{}, mistyped); !errors.Is(err, ErrApprovalPasskey) {
		t.Errorf("a value that is neither: %v", err)
	}
}

func TestPasskeysAreForAppURLsSite(t *testing.T) {
	for url, want := range map[string]domain.RelyingParty{
		"https://ergon.example":       {ID: "ergon.example", Origin: "https://ergon.example"},
		"https://ergon.example:8443/": {ID: "ergon.example", Origin: "https://ergon.example:8443"},
		"https://Ergon.Example:443":   {ID: "ergon.example", Origin: "https://ergon.example"},
		"http://localhost:8000":       {ID: "localhost", Origin: "http://localhost:8000"},
		"http://ergon.example":        {}, "https://192.0.2.7": {}, "": {}, "https://": {}, "://": {},
	} {
		if got := relyingParty(url); got != want {
			t.Errorf("%q: %+v, want %+v", url, got, want)
		}
	}
}

func TestWithPasskeyReadsTheFormsField(t *testing.T) {
	c, err := WithPasskey(domain.Caller{}, `{"id":"aQ==","client_data":"Yw==","auth_data":"YQ==","signature":"cw=="}`)
	if err != nil || c.Passkey == nil || string(c.Passkey.CredentialID)+string(c.Passkey.ClientData)+string(c.Passkey.AuthData)+string(c.Passkey.Signature) != "icas" {
		t.Errorf("a whole answer: %+v, %v", c.Passkey, err)
	}
	if c, err = WithPasskey(domain.Caller{}, ""); err != nil || c.Passkey != nil {
		t.Errorf("no answer: %+v, %v", c.Passkey, err)
	}
	if _, err = WithPasskey(domain.Caller{}, "{"); err == nil {
		t.Error("a broken answer was taken")
	}
}
