package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/tests"
)

// Behind the pod's TLS proxy (10#4; risk checks B9 and A2 on the cluster, decisions W1-17a and
// W1-17b).

func TestRedirectsKeepHTTPSBehindTheLoopbackProxy(t *testing.T) {
	client := tests.New(t)

	res := client.WithIP("127.0.0.1").WithHeader("X-Forwarded-Proto", "https").WithoutRedirects().Get("/tasks")
	res.AssertRedirect("/login")
	if got := res.Header.Get("Location"); !strings.HasPrefix(got, "https://") {
		t.Errorf("Location = %q, want an https URL", got)
	}
}

func TestForwardedHeadersFromAnyOtherCallerAreIgnored(t *testing.T) {
	client := tests.New(t)

	res := client.WithIP("203.0.113.7").WithHeader("X-Forwarded-Proto", "https").WithoutRedirects().Get("/tasks")
	res.AssertRedirect("/login")
	if got := res.Header.Get("Location"); strings.HasPrefix(got, "https://") {
		t.Errorf("Location = %q: a forwarded header from an untrusted caller was believed", got)
	}
}

func TestEveryPageSharesTheReverbKeyAndNeverTheSecret(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"BROADCAST_CONNECTION": "reverb",
		"REVERB_APP_ID":        "app-id",
		"REVERB_APP_KEY":       "public-key",
		"REVERB_APP_SECRET":    "never-shared",
	}))
	user := client.Create(factories.User)

	login := client.Get("/login").AssertOK().AssertProp("echo.key", "public-key")
	live := client.ActingAs(&user).Get("/tasks").AssertOK().AssertProp("echo.key", "public-key")
	for _, res := range []*webtest.Response{login, live} {
		if strings.Contains(res.Body, "never-shared") {
			t.Error("a page carries the Reverb secret")
		}
	}
}

func TestTheKeyIsEmptyWhenBroadcastingIsOff(t *testing.T) {
	client := tests.New(t) // BROADCAST_CONNECTION=discard

	client.Get("/login").AssertOK().AssertProp("echo.key", "")
}
