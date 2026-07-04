// Package sshca provides an abstraction for SSH Certificate Authority operations.
// It supports multiple backends (step-ca, Teleport, etc.) through the CertAuthority interface.
package sshca

import (
	"context"
	"time"
)

// CertAuthority defines SSH CA operations.
// Implementations: StepCAClient (step-ca), with room for future backends.
type CertAuthority interface {
	// SignUserCert signs an SSH user certificate with the given principals.
	SignUserCert(ctx context.Context, req UserCertRequest) (*CertResponse, error)

	// SignHostCert signs an SSH host certificate.
	SignHostCert(ctx context.Context, req HostCertRequest) (*CertResponse, error)

	// GetCARoots returns the CA public keys for sshd configuration.
	GetCARoots(ctx context.Context) (*CARootsResponse, error)

	// Ping checks if the CA backend is reachable.
	Ping(ctx context.Context) error

	// Close releases resources.
	Close() error
}

// UserCertRequest contains parameters for signing a user SSH certificate.
type UserCertRequest struct {
	// PublicKey is the user's SSH public key in wire format.
	// If nil, a new ECDSA P-256 key pair will be generated.
	PublicKey []byte

	// Username is the user identifier (from OneAuth).
	Username string

	// Principals are the SSH certificate principals (determined by RBAC layer).
	Principals []string

	// TTL is the certificate validity duration.
	TTL time.Duration

	// Extensions are optional SSH certificate extensions.
	Extensions map[string]string
}

// HostCertRequest contains parameters for signing a host SSH certificate.
type HostCertRequest struct {
	// PublicKey is the host's SSH public key in wire format.
	PublicKey []byte

	// Hostnames are the hostnames to include as principals.
	Hostnames []string

	// TTL is the certificate validity duration.
	TTL time.Duration
}

// CertResponse contains a signed SSH certificate.
type CertResponse struct {
	// PrivateKey is the SSH private key in PEM format (only for user certs when key was generated).
	PrivateKey []byte

	// Certificate is the SSH certificate in OpenSSH authorized_keys format.
	Certificate []byte

	// ExpiresAt is when the certificate expires.
	ExpiresAt time.Time

	// Serial is the certificate serial number (for revocation tracking).
	Serial string
}

// CARootsResponse contains the CA public keys.
type CARootsResponse struct {
	// UserCAPublicKey is the user CA public key (for sshd TrustedUserCAKeys).
	UserCAPublicKey []byte

	// HostCAPublicKey is the host CA public key (for client known_hosts @cert-authority).
	HostCAPublicKey []byte
}
