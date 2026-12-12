// Package canarye4 calls a function with a known advisory (E4 canary; never merged).
package canarye4

import jwt "github.com/dgrijalva/jwt-go"

// Check reaches the vulnerable audience check.
func Check() bool {
	return jwt.MapClaims{"aud": "x"}.VerifyAudience("x", false)
}
