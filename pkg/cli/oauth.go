package cli

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
)

// GenerateRandomString generates a cryptographically secure random string
func GenerateRandomString(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random string: %w", err)
	}
	return hex.EncodeToString(bytes)[:length], nil
}

// GeneratePKCEPair generates a PKCE code_verifier and code_challenge pair
func GeneratePKCEPair() (verifier string, challenge string, err error) {
	// Generate code_verifier (43-128 characters)
	verifierBytes := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, verifierBytes); err != nil {
		return "", "", fmt.Errorf("failed to generate code verifier: %w", err)
	}
	verifier = base64URLEncode(verifierBytes)

	// Generate code_challenge = BASE64URL(SHA256(code_verifier))
	h := sha256.New()
	h.Write([]byte(verifier))
	challenge = base64URLEncode(h.Sum(nil))

	return verifier, challenge, nil
}

// base64URLEncode encodes bytes to base64url (RFC 4648) without padding
func base64URLEncode(data []byte) string {
	return base64.RawURLEncoding.EncodeToString(data)
}
