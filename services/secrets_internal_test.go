package services

import "testing"

func TestCryptoSecretsAreRandom(t *testing.T) {
	a, b := cryptoSecrets{}.Random(), cryptoSecrets{}.Random()
	if a == b || a == [32]byte{} {
		t.Errorf("two secrets' random bytes: %x and %x", a, b)
	}
}
