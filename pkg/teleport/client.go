// Package teleport provides a client for interacting with Teleport Auth API.
// This implements the "Certificate Bridge" pattern where OneSystem acts as
// an intermediary, issuing Teleport certificates based on OneAuth identity.
package teleport

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Client wraps the Teleport API client for certificate operations.
// For Phase 1, this uses tctl command-line tool instead of Go SDK to avoid
// complex dependency management. Phase 2 will migrate to native Go SDK.
type Client struct {
	authServer   string
	identityFile string
}

// Config holds configuration for the Teleport client.
type Config struct {
	// AuthServer is the Teleport Auth/Proxy server address (e.g., "teleport.h2os.cloud:13443")
	AuthServer string

	// IdentityFile is the path to the tbot-generated identity file
	IdentityFile string
}

// CertificateResponse contains the generated SSH certificate and private key.
type CertificateResponse struct {
	// PrivateKey is the SSH private key in PEM format
	PrivateKey []byte

	// SSHCert is the SSH certificate in OpenSSH format
	SSHCert []byte

	// ExpiresAt is when the certificate expires
	ExpiresAt time.Time

	// Username is the Teleport username
	Username string
}

// NewClient creates a new Teleport API client using the bot identity file.
func NewClient(ctx context.Context, cfg Config) (*Client, error) {
	// Check if identity file exists
	if _, err := os.Stat(cfg.IdentityFile); os.IsNotExist(err) {
		return nil, fmt.Errorf("identity file not found: %s (is tbot running?)", cfg.IdentityFile)
	}

	return &Client{
		authServer:   cfg.AuthServer,
		identityFile: cfg.IdentityFile,
	}, nil
}

// GetProxyAddr returns the Teleport proxy address.
func (c *Client) GetProxyAddr() string {
	return c.authServer
}

// GenerateUserCert generates an SSH certificate for the specified user.
// Returns both the private key and the certificate so the CLI can use them
// for direct SSH connections to Teleport nodes (port 3022).
func (c *Client) GenerateUserCert(ctx context.Context, username string, logins []string, ttl time.Duration) (*CertificateResponse, error) {
	// Set default TTL if not provided
	if ttl == 0 {
		ttl = 8 * time.Hour
	}

	// Cap TTL at 24 hours for security
	if ttl > 24*time.Hour {
		ttl = 24 * time.Hour
	}

	// Create temp file for output
	certFile := fmt.Sprintf("/tmp/onesystem-cert-%s-%d", username, time.Now().UnixNano())

	// Build tctl command
	// tctl auth sign --user=<user> --out=<file> --ttl=<duration> --format=openssh
	args := []string{
		"auth", "sign",
		"--user=" + username,
		"--out=" + certFile,
		"--ttl=" + ttl.String(),
		"--format=openssh",
		"-i", c.identityFile,
		"--proxy=" + c.authServer,
	}

	cmd := exec.CommandContext(ctx, "tctl", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("tctl auth sign failed: %w\nOutput: %s", err, string(output))
	}

	// Read generated private key
	privateKey, err := os.ReadFile(certFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read generated private key: %w", err)
	}

	// Read generated certificate
	sshCert, err := os.ReadFile(certFile + "-cert.pub")
	if err != nil {
		return nil, fmt.Errorf("failed to read generated certificate: %w", err)
	}

	// Clean up temp files
	os.Remove(certFile)
	os.Remove(certFile + "-cert.pub")
	os.Remove(certFile + ".pub")

	return &CertificateResponse{
		PrivateKey: privateKey,
		SSHCert:    sshCert,
		ExpiresAt:  time.Now().Add(ttl),
		Username:   username,
	}, nil
}

// ListNodes returns the list of registered Teleport nodes.
func (c *Client) ListNodes(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "tctl", "nodes", "ls",
		"-i", c.identityFile,
		"--proxy="+c.authServer,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("tctl nodes ls failed: %w\nOutput: %s", err, string(output))
	}
	return string(output), nil
}

// Close closes the Teleport client connection (no-op for tctl-based impl).
func (c *Client) Close() error {
	return nil
}

// Ping checks if the Teleport cluster is reachable via tctl status.
func (c *Client) Ping(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "tctl", "status",
		"-i", c.identityFile,
		"--proxy="+c.authServer,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("teleport unreachable: %w\nOutput: %s", err, string(output))
	}
	// Check if output indicates healthy cluster
	if !strings.Contains(string(output), "Cluster") {
		return fmt.Errorf("unexpected tctl status output: %s", string(output))
	}
	return nil
}
