package rest

import "testing"

// TestReprDigestReadsTheSHA256Member: RFC 9530's sha-256 member as hex; anything else is no digest.
func TestReprDigestReadsTheSHA256Member(t *testing.T) {
	if got, ok := reprDigest("md5=:AAAA:, sha-256=:LPJNul+wow4m6DsqxbninhsWHlwfp0JecwQzYpOLmCQ=:"); !ok || got != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Errorf("got %q %v", got, ok)
	}
	for _, bad := range []string{"sha-256=:nope:", "md5=:AAAA:", "sha-256"} {
		if _, ok := reprDigest(bad); ok {
			t.Errorf("%q read as a digest", bad)
		}
	}
}
