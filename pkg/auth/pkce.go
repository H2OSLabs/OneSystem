package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
)

// GeneratePKCEPair generates a code verifier and code challenge for PKCE
func GeneratePKCEPair() (verifier string, challenge string, err error) {
	// 1. Generate code verifier (random 32 bytes)
	// Recommended length: 43-128 characters
	verifierBytes := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, verifierBytes); err != nil {
		return "", "", err
	}
	// Use RawURLEncoding to avoid padding '='
	verifier = base64.RawURLEncoding.EncodeToString(verifierBytes)

	// 2. Generate code challenge = BASE64URL(SHA256(code_verifier))
	h := sha256.New()
	h.Write([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	return verifier, challenge, nil
}
