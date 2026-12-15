package rest

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// reprDigest reads the sha-256 member of a Repr-Digest field as lower-case hex.
func reprDigest(field string) (string, bool) {
	for item := range strings.SplitSeq(field, ",") {
		name, value, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || !strings.EqualFold(name, "sha-256") {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(strings.Trim(value, ":"))
		if err != nil || len(b) != 32 {
			return "", false
		}
		return hex.EncodeToString(b), true
	}
	return "", false
}
