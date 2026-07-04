package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// Host key paths in order of preference
	hostKeyECDSA   = "/etc/ssh/ssh_host_ecdsa_key.pub"
	hostKeyED25519 = "/etc/ssh/ssh_host_ed25519_key.pub"
	hostKeyRSA     = "/etc/ssh/ssh_host_rsa_key.pub"

	// Host cert renewal check interval
	hostCertCheckInterval = 24 * time.Hour
	// Renew when cert expires within this window
	hostCertRenewWindow = 7 * 24 * time.Hour
)

// hostKeyInfo describes the host key type and file paths.
type hostKeyInfo struct {
	PubKeyPath string
	CertPath   string
	KeyType    string // "ecdsa", "ed25519", "rsa"
}

// detectHostKey finds the first available SSH host public key.
func detectHostKey() (*hostKeyInfo, error) {
	candidates := []hostKeyInfo{
		{PubKeyPath: hostKeyECDSA, CertPath: "/etc/ssh/ssh_host_ecdsa_key-cert.pub", KeyType: "ecdsa"},
		{PubKeyPath: hostKeyED25519, CertPath: "/etc/ssh/ssh_host_ed25519_key-cert.pub", KeyType: "ed25519"},
		{PubKeyPath: hostKeyRSA, CertPath: "/etc/ssh/ssh_host_rsa_key-cert.pub", KeyType: "rsa"},
	}
	for _, c := range candidates {
		if _, err := os.Stat(c.PubKeyPath); err == nil {
			return &c, nil
		}
	}
	return nil, fmt.Errorf("no SSH host public key found (tried ecdsa, ed25519, rsa)")
}

// HostCertRequest is the payload for POST /api/v1/agent/host-cert.
type HostCertRequest struct {
	PublicKey string   `json:"public_key"`
	Hostnames []string `json:"hostnames"`
}

// HostCertResponse is the response from POST /api/v1/agent/host-cert.
type HostCertResponse struct {
	Certificate string `json:"certificate"`
	ExpiresAt   string `json:"expires_at"`
}

// RequestHostCert requests a signed host certificate from the API server.
func RequestHostCert(client *APIClient) error {
	// 1. Detect host key
	hk, err := detectHostKey()
	if err != nil {
		return err
	}

	// 2. Read public key
	pubKeyBytes, err := os.ReadFile(hk.PubKeyPath)
	if err != nil {
		return fmt.Errorf("failed to read host public key %s: %w", hk.PubKeyPath, err)
	}
	pubKey := strings.TrimSpace(string(pubKeyBytes))

	// 3. Collect hostnames (hostname + any IPs)
	hostname, _ := os.Hostname()
	hostnames := []string{hostname}

	// Add IP addresses from hardware info
	hw := CollectHardwareInfo()
	if hw != nil {
		for _, ip := range hw.IPs {
			if ip != "" && ip != "127.0.0.1" && ip != "::1" {
				hostnames = append(hostnames, ip)
			}
		}
	}

	// 4. POST to API server
	req := HostCertRequest{
		PublicKey: pubKey,
		Hostnames: hostnames,
	}
	body, err := client.doRequest("POST", "/api/v1/agent/host-cert", req)
	if err != nil {
		return fmt.Errorf("host cert request failed: %w", err)
	}

	var resp HostCertResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("failed to parse host cert response: %w", err)
	}

	if resp.Certificate == "" {
		return fmt.Errorf("server returned empty certificate")
	}

	// 5. Write certificate file
	if err := os.WriteFile(hk.CertPath, []byte(resp.Certificate+"\n"), 0644); err != nil {
		return fmt.Errorf("failed to write host certificate to %s: %w", hk.CertPath, err)
	}
	log.Printf("[agent] Wrote host certificate to %s", hk.CertPath)

	// 6. Configure sshd to use the host certificate
	if err := configureHostCert(hk.CertPath); err != nil {
		return fmt.Errorf("failed to configure sshd for host cert: %w", err)
	}

	// 7. Restart sshd
	if err := restartSSHD(); err != nil {
		return fmt.Errorf("failed to restart sshd: %w", err)
	}
	log.Printf("[agent] sshd restarted with host certificate")

	return nil
}

// configureHostCert ensures sshd_config.d/onesystem.conf includes HostCertificate directive.
func configureHostCert(certPath string) error {
	// Read existing config
	data, err := os.ReadFile(sshdConfigFile)
	if err != nil {
		// If the file doesn't exist, we'll create it with just the host cert line.
		// But normally ConfigureSSHD should have been called during install.
		data = []byte("")
	}

	content := string(data)
	directive := fmt.Sprintf("HostCertificate %s", certPath)

	// Check if already configured
	if strings.Contains(content, directive) {
		return nil
	}

	// Remove any old HostCertificate lines
	lines := strings.Split(content, "\n")
	var filtered []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "HostCertificate ") {
			continue
		}
		filtered = append(filtered, line)
	}

	// Add the directive
	filtered = append(filtered, directive)
	newContent := strings.Join(filtered, "\n")

	if err := os.WriteFile(sshdConfigFile, []byte(newContent), 0644); err != nil {
		return fmt.Errorf("failed to write sshd config: %w", err)
	}

	// Validate config
	if err := exec.Command("sshd", "-t").Run(); err != nil {
		// Revert on validation failure
		os.WriteFile(sshdConfigFile, data, 0644)
		return fmt.Errorf("sshd config validation failed after adding HostCertificate: %w", err)
	}

	return nil
}

// hostCertRenewalLoop checks daily if the host certificate needs renewal.
func (a *Agent) hostCertRenewalLoop() {
	// Try to get a host cert on startup if we don't have one
	hk, err := detectHostKey()
	if err != nil {
		log.Printf("[agent] Host cert renewal: no host key found, skipping: %v", err)
		return
	}

	// Check if cert exists; if not, request one
	if _, err := os.Stat(hk.CertPath); os.IsNotExist(err) {
		log.Println("[agent] No host certificate found, requesting initial cert...")
		if err := RequestHostCert(a.client); err != nil {
			log.Printf("[agent] Initial host cert request failed: %v", err)
		}
	}

	ticker := time.NewTicker(hostCertCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.checkAndRenewHostCert(hk)
		case <-a.ctx.Done():
			return
		}
	}
}

// checkAndRenewHostCert renews the host cert if it expires within the renewal window.
func (a *Agent) checkAndRenewHostCert(hk *hostKeyInfo) {
	certData, err := os.ReadFile(hk.CertPath)
	if err != nil {
		log.Printf("[agent] Host cert renewal: cannot read cert %s, requesting new cert", hk.CertPath)
		if err := RequestHostCert(a.client); err != nil {
			log.Printf("[agent] Host cert renewal failed: %v", err)
		}
		return
	}

	// Parse the certificate to check expiry using ssh-keygen
	expiry, err := parseCertExpiry(hk.CertPath)
	if err != nil {
		log.Printf("[agent] Host cert renewal: cannot parse cert expiry: %v", err)
		// If we can't parse it but the file exists, try renewal anyway if it's old
		info, statErr := os.Stat(hk.CertPath)
		if statErr == nil && time.Since(info.ModTime()) > 23*24*time.Hour {
			log.Println("[agent] Host cert file is old, renewing...")
			if err := RequestHostCert(a.client); err != nil {
				log.Printf("[agent] Host cert renewal failed: %v", err)
			}
		}
		return
	}
	_ = certData

	timeUntilExpiry := time.Until(expiry)
	if timeUntilExpiry < hostCertRenewWindow {
		log.Printf("[agent] Host cert expires in %s (< %s), renewing...", timeUntilExpiry.Round(time.Hour), hostCertRenewWindow)
		if err := RequestHostCert(a.client); err != nil {
			log.Printf("[agent] Host cert renewal failed: %v", err)
		}
	} else {
		log.Printf("[agent] Host cert valid for %s, no renewal needed", timeUntilExpiry.Round(time.Hour))
	}
}

// parseCertExpiry uses ssh-keygen to extract the certificate's valid-before time.
func parseCertExpiry(certPath string) (time.Time, error) {
	out, err := exec.Command("ssh-keygen", "-L", "-f", certPath).Output()
	if err != nil {
		return time.Time{}, fmt.Errorf("ssh-keygen -L failed: %w", err)
	}

	// Parse output looking for "Valid:" line
	// Format: "Valid: from 2024-01-01T00:00:00 to 2024-02-01T00:00:00"
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Valid:") {
			continue
		}
		// Extract the "to" timestamp
		parts := strings.Split(line, " to ")
		if len(parts) != 2 {
			continue
		}
		toStr := strings.TrimSpace(parts[1])
		// Try several time formats
		for _, layout := range []string{
			"2006-01-02T15:04:05",
			"2006-01-02T15:04:05Z",
			time.RFC3339,
		} {
			t, err := time.Parse(layout, toStr)
			if err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("unable to parse expiry time: %s", toStr)
	}

	return time.Time{}, fmt.Errorf("no Valid line found in ssh-keygen output")
}
