package sshca

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"gopkg.in/yaml.v3"
)

// StepCAClient implements CertAuthority using step-ca REST API.
// It uses the JWK provisioner to sign certificates on behalf of users,
// calling step-ca's HTTP endpoints directly to avoid the heavy
// smallstep/certificates Go SDK dependency.
type StepCAClient struct {
	caURL      string
	httpClient *http.Client

	// JWK provisioner credentials
	jwkKeyID      string
	jwkPrivateKey *ecdsa.PrivateKey
	provisioner   string
}

// StepCAConfig holds configuration for the step-ca client.
type StepCAConfig struct {
	// CAURL is the step-ca server URL (e.g., "https://step-ca.h2os.cloud:8443").
	CAURL string

	// CARootFile is the path to the CA root certificate PEM file (for TLS verification).
	// If empty, TLS verification is skipped (dev mode only).
	CARootFile string

	// JWKKeyFile is the path to the JWK provisioner private key file (JWK JSON or PEM).
	JWKKeyFile string

	// JWKKeyPassword is the password to decrypt the JWK key (reserved, not yet used).
	JWKKeyPassword string

	// Provisioner is the provisioner name (e.g., "onesystem-api").
	Provisioner string
}

// NewStepCAClient creates a new step-ca client.
func NewStepCAClient(cfg StepCAConfig) (*StepCAClient, error) {
	if cfg.CAURL == "" {
		return nil, fmt.Errorf("step-ca URL is required")
	}
	if cfg.JWKKeyFile == "" {
		return nil, fmt.Errorf("JWK key file is required")
	}
	if cfg.Provisioner == "" {
		cfg.Provisioner = "onesystem-api"
	}

	// Load JWK private key
	privKey, keyID, err := loadJWKKey(cfg.JWKKeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load JWK key: %w", err)
	}

	// Build HTTP client with TLS
	tlsConfig := &tls.Config{}
	if cfg.CARootFile != "" {
		caCert, err := os.ReadFile(cfg.CARootFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA root file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caCert) {
			return nil, fmt.Errorf("failed to parse CA root certificate")
		}
		tlsConfig.RootCAs = pool
	} else {
		tlsConfig.InsecureSkipVerify = true
	}

	return &StepCAClient{
		caURL: strings.TrimRight(cfg.CAURL, "/"),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: tlsConfig,
			},
		},
		jwkKeyID:      keyID,
		jwkPrivateKey: privKey,
		provisioner:   cfg.Provisioner,
	}, nil
}

// SignUserCert signs an SSH user certificate via step-ca POST /ssh/sign.
func (c *StepCAClient) SignUserCert(ctx context.Context, req UserCertRequest) (*CertResponse, error) {
	if req.Username == "" {
		return nil, fmt.Errorf("username is required")
	}
	if len(req.Principals) == 0 {
		req.Principals = []string{req.Username}
	}
	if req.TTL == 0 {
		req.TTL = 8 * time.Hour
	}
	if req.TTL > 24*time.Hour {
		req.TTL = 24 * time.Hour
	}

	// Generate ephemeral key pair if not provided
	var privateKeyPEM []byte
	var sshPubKey ssh.PublicKey

	if req.PublicKey != nil {
		var err error
		sshPubKey, err = ssh.ParsePublicKey(req.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("failed to parse provided public key: %w", err)
		}
	} else {
		privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("failed to generate ephemeral key: %w", err)
		}
		derBytes, err := x509.MarshalECPrivateKey(privKey)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal private key: %w", err)
		}
		privateKeyPEM = pem.EncodeToMemory(&pem.Block{
			Type:  "EC PRIVATE KEY",
			Bytes: derBytes,
		})
		sshPubKey, err = ssh.NewPublicKey(&privKey.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("failed to create SSH public key: %w", err)
		}
	}

	now := time.Now()
	token, err := c.createProvisionerToken(req.Username, "user", req.Principals, now)
	if err != nil {
		return nil, fmt.Errorf("failed to create provisioner token: %w", err)
	}

	// step-ca expects publicKey as base64-encoded wire format,
	// and validAfter/validBefore as RFC3339 time strings.
	signReq := map[string]interface{}{
		"publicKey":   base64.StdEncoding.EncodeToString(sshPubKey.Marshal()),
		"ott":         token,
		"certType":    "user",
		"principals":  req.Principals,
		"validAfter":  now.Format(time.RFC3339),
		"validBefore": now.Add(req.TTL).Format(time.RFC3339),
	}

	respBody, err := c.doPost(ctx, "/ssh/sign", signReq)
	if err != nil {
		return nil, fmt.Errorf("step-ca /ssh/sign failed: %w", err)
	}

	var signResp sshSignResponse
	if err := json.Unmarshal(respBody, &signResp); err != nil {
		return nil, fmt.Errorf("failed to parse /ssh/sign response: %w", err)
	}

	if signResp.Crt == "" {
		return nil, fmt.Errorf("step-ca returned empty certificate")
	}

	// step-ca returns certificate as base64-encoded raw bytes.
	// Decode and parse to extract serial/expiry, then convert to OpenSSH format.
	certBytes, err := base64.StdEncoding.DecodeString(signResp.Crt)
	if err != nil {
		return nil, fmt.Errorf("failed to decode certificate base64: %w", err)
	}

	pubKey, err := ssh.ParsePublicKey(certBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse returned certificate: %w", err)
	}
	cert, ok := pubKey.(*ssh.Certificate)
	if !ok {
		return nil, fmt.Errorf("returned key is not an SSH certificate")
	}

	// Convert to OpenSSH authorized_keys format for the client
	certAuthorizedKey := ssh.MarshalAuthorizedKey(cert)

	return &CertResponse{
		PrivateKey:  privateKeyPEM,
		Certificate: certAuthorizedKey,
		ExpiresAt:   time.Unix(int64(cert.ValidBefore), 0),
		Serial:      fmt.Sprintf("%d", cert.Serial),
	}, nil
}

// SignHostCert signs an SSH host certificate via step-ca POST /ssh/sign.
func (c *StepCAClient) SignHostCert(ctx context.Context, req HostCertRequest) (*CertResponse, error) {
	if len(req.Hostnames) == 0 {
		return nil, fmt.Errorf("at least one hostname is required")
	}
	if req.PublicKey == nil {
		return nil, fmt.Errorf("host public key is required")
	}
	if req.TTL == 0 {
		req.TTL = 720 * time.Hour // 30 days
	}

	now := time.Now()
	token, err := c.createProvisionerToken(req.Hostnames[0], "host", req.Hostnames, now)
	if err != nil {
		return nil, fmt.Errorf("failed to create provisioner token: %w", err)
	}

	signReq := map[string]interface{}{
		"publicKey":   base64.StdEncoding.EncodeToString(req.PublicKey),
		"ott":         token,
		"certType":    "host",
		"principals":  req.Hostnames,
		"validAfter":  now.Format(time.RFC3339),
		"validBefore": now.Add(req.TTL).Format(time.RFC3339),
	}

	respBody, err := c.doPost(ctx, "/ssh/sign", signReq)
	if err != nil {
		return nil, fmt.Errorf("step-ca /ssh/sign (host) failed: %w", err)
	}

	var signResp sshSignResponse
	if err := json.Unmarshal(respBody, &signResp); err != nil {
		return nil, fmt.Errorf("failed to parse /ssh/sign response: %w", err)
	}

	if signResp.Crt == "" {
		return nil, fmt.Errorf("step-ca returned empty host certificate")
	}

	certBytes, err := base64.StdEncoding.DecodeString(signResp.Crt)
	if err != nil {
		return nil, fmt.Errorf("failed to decode host certificate base64: %w", err)
	}

	pubKey, err := ssh.ParsePublicKey(certBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse returned host certificate: %w", err)
	}
	cert, ok := pubKey.(*ssh.Certificate)
	if !ok {
		return nil, fmt.Errorf("returned key is not an SSH certificate")
	}

	certAuthorizedKey := ssh.MarshalAuthorizedKey(cert)

	return &CertResponse{
		Certificate: certAuthorizedKey,
		ExpiresAt:   time.Unix(int64(cert.ValidBefore), 0),
		Serial:      fmt.Sprintf("%d", cert.Serial),
	}, nil
}

// GetCARoots returns the SSH CA public keys from step-ca GET /ssh/roots.
func (c *StepCAClient) GetCARoots(ctx context.Context) (*CARootsResponse, error) {
	respBody, err := c.doGet(ctx, "/ssh/roots")
	if err != nil {
		return nil, fmt.Errorf("step-ca /ssh/roots failed: %w", err)
	}

	var rootsResp sshRootsResponse
	if err := json.Unmarshal(respBody, &rootsResp); err != nil {
		return nil, fmt.Errorf("failed to parse /ssh/roots response: %w", err)
	}

	resp := &CARootsResponse{}
	// step-ca returns base64-encoded raw public key bytes.
	// Convert to OpenSSH authorized_keys format: "ecdsa-sha2-nistp256 <base64>"
	for _, keyB64 := range rootsResp.UserKeys {
		pubLine := formatSSHPublicKey(keyB64)
		resp.UserCAPublicKey = append(resp.UserCAPublicKey, []byte(pubLine)...)
		resp.UserCAPublicKey = append(resp.UserCAPublicKey, '\n')
	}
	for _, keyB64 := range rootsResp.HostKeys {
		pubLine := formatSSHPublicKey(keyB64)
		resp.HostCAPublicKey = append(resp.HostCAPublicKey, []byte(pubLine)...)
		resp.HostCAPublicKey = append(resp.HostCAPublicKey, '\n')
	}

	return resp, nil
}

// Ping checks if step-ca is reachable via GET /health.
func (c *StepCAClient) Ping(ctx context.Context) error {
	_, err := c.doGet(ctx, "/health")
	return err
}

// Close is a no-op for the HTTP-based client.
func (c *StepCAClient) Close() error {
	return nil
}

// Ensure StepCAClient implements CertAuthority.
var _ CertAuthority = (*StepCAClient)(nil)

// --- Internal helpers ---

// createProvisionerToken creates a JWT signed with the JWK provisioner key.
// For SSH signing, the token must include "step.ssh" claim to indicate
// this is an SSH provisioning token (required by step-ca JWK provisioner).
func (c *StepCAClient) createProvisionerToken(subject string, certType string, principals []string, now time.Time) (string, error) {
	header := map[string]string{
		"alg": "ES256",
		"typ": "JWT",
		"kid": c.jwkKeyID,
	}

	jti, err := randomHex(16)
	if err != nil {
		return "", err
	}

	claims := map[string]interface{}{
		"iss": c.provisioner,
		"sub": subject,
		"aud": c.caURL + "/ssh/sign",
		"iat": now.Unix(),
		"nbf": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
		"jti": jti,
		// step-ca requires this claim to identify SSH provisioning tokens
		"step": map[string]interface{}{
			"ssh": map[string]interface{}{
				"certType":   certType,
				"principals": principals,
			},
		},
	}

	headerJSON, _ := json.Marshal(header)
	claimsJSON, _ := json.Marshal(claims)

	b64url := base64.RawURLEncoding
	headerB64 := b64url.EncodeToString(headerJSON)
	claimsB64 := b64url.EncodeToString(claimsJSON)

	signingInput := headerB64 + "." + claimsB64

	hash := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, c.jwkPrivateKey, hash[:])
	if err != nil {
		return "", fmt.Errorf("failed to sign JWT: %w", err)
	}

	// R || S encoding, each padded to 32 bytes for P-256
	sig := make([]byte, 64)
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	copy(sig[32-len(rBytes):32], rBytes)
	copy(sig[64-len(sBytes):], sBytes)

	sigB64 := b64url.EncodeToString(sig)

	return signingInput + "." + sigB64, nil
}

func (c *StepCAClient) doPost(ctx context.Context, path string, body interface{}) ([]byte, error) {
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.caURL+path, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

func (c *StepCAClient) doGet(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.caURL+path, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// --- Response types ---

type sshSignResponse struct {
	Crt string `json:"crt"`
}

// sshRootsResponse matches step-ca GET /ssh/roots response.
// step-ca returns base64-encoded raw public key bytes as string arrays.
type sshRootsResponse struct {
	UserKeys []string `json:"userKey"`
	HostKeys []string `json:"hostKey"`
}

// --- JWK Key loading ---

type jwkKey struct {
	Kty string `json:"kty" yaml:"kty"`
	Crv string `json:"crv" yaml:"crv"`
	X   string `json:"x" yaml:"x"`
	Y   string `json:"y" yaml:"y"`
	D   string `json:"d" yaml:"d"`
	Kid string `json:"kid" yaml:"kid"`
}

func loadJWKKey(path string) (*ecdsa.PrivateKey, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read key file: %w", err)
	}

	// Try PEM format first
	if block, _ := pem.Decode(data); block != nil {
		key, err := x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return nil, "", fmt.Errorf("failed to parse PEM EC key: %w", err)
		}
		kid := jwkThumbprint(key)
		return key, kid, nil
	}

	// Try JWK JSON
	var jwk jwkKey
	if err := json.Unmarshal(data, &jwk); err != nil {
		if err := yaml.Unmarshal(data, &jwk); err != nil {
			return nil, "", fmt.Errorf("key file is neither PEM nor JWK JSON/YAML")
		}
	}

	if jwk.Kty != "EC" || jwk.Crv != "P-256" {
		return nil, "", fmt.Errorf("only EC P-256 JWK keys are supported (got kty=%s, crv=%s)", jwk.Kty, jwk.Crv)
	}

	b64url := base64.RawURLEncoding
	xBytes, err := b64url.DecodeString(jwk.X)
	if err != nil {
		return nil, "", fmt.Errorf("failed to decode JWK x: %w", err)
	}
	yBytes, err := b64url.DecodeString(jwk.Y)
	if err != nil {
		return nil, "", fmt.Errorf("failed to decode JWK y: %w", err)
	}
	dBytes, err := b64url.DecodeString(jwk.D)
	if err != nil {
		return nil, "", fmt.Errorf("failed to decode JWK d: %w", err)
	}

	key := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(xBytes),
			Y:     new(big.Int).SetBytes(yBytes),
		},
		D: new(big.Int).SetBytes(dBytes),
	}

	kid := jwk.Kid
	if kid == "" {
		kid = jwkThumbprint(key)
	}

	return key, kid, nil
}

// jwkThumbprint computes the JWK Thumbprint (RFC 7638) for an EC P-256 key.
// This matches the "kid" that step-ca generates for JWK provisioners.
func jwkThumbprint(key *ecdsa.PrivateKey) string {
	// RFC 7638: for EC keys, the thumbprint input is {"crv":"P-256","kty":"EC","x":"...","y":"..."}
	// with base64url-encoded coordinates, sorted lexicographically by key name.
	b64url := base64.RawURLEncoding
	x := b64url.EncodeToString(key.PublicKey.X.Bytes())
	y := b64url.EncodeToString(key.PublicKey.Y.Bytes())
	// Canonical JSON (keys sorted: crv, kty, x, y)
	thumbInput := fmt.Sprintf(`{"crv":"P-256","kty":"EC","x":"%s","y":"%s"}`, x, y)
	h := sha256.Sum256([]byte(thumbInput))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// formatSSHPublicKey converts a base64-encoded raw SSH public key
// to OpenSSH authorized_keys format (e.g., "ecdsa-sha2-nistp256 AAAA...").
func formatSSHPublicKey(keyB64 string) string {
	keyBytes, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return keyB64 // fallback: return as-is
	}
	pubKey, err := ssh.ParsePublicKey(keyBytes)
	if err != nil {
		return keyB64
	}
	// MarshalAuthorizedKey returns "type base64\n"
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pubKey)))
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
