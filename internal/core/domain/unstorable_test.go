package domain_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestUnstorableJSON(t *testing.T) {
	for text, want := range map[string]bool{
		`{"k":"ok"}`:                       false,
		`{"k":1e400}`:                      false,
		`{"k":"\ud83d\ude80 \u00e9"}`:      false,
		`{"k":"\\u0000"}`:                  false,
		`{"k":"\\\u0000"}`:                 true,
		`{"k":"\u0000"}`:                   true,
		`{"k":"\u0000","k":"ok"}`:          true,
		`{"\u0000":1}`:                     true,
		`{"k":"\ud800"}`:                   true,
		`{"k":"\udc00"}`:                   true,
		`{"k":"\ud800\u0041"}`:             true,
		`{"k":"a"}` + string([]byte{0xff}): true,
	} {
		if got := domain.UnstorableJSON([]byte(text)); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}
