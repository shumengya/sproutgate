package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// VerifyPKCES256 校验 RFC 7636 S256：BASE64URL(SHA256(verifier)) == challenge。
func VerifyPKCES256(codeVerifier, codeChallenge string) error {
	verifier := strings.TrimSpace(codeVerifier)
	challenge := strings.TrimSpace(codeChallenge)
	if verifier == "" {
		return errors.New("code_verifier is required")
	}
	if len(verifier) < 43 || len(verifier) > 128 {
		return errors.New("invalid code_verifier length")
	}
	if challenge == "" {
		return errors.New("code_challenge is required")
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	if computed != challenge {
		return errors.New("pkce verification failed")
	}
	return nil
}
