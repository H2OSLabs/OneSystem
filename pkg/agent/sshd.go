package agent

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

const (
	sshdConfigDir  = "/etc/ssh/sshd_config.d"
	sshdConfigFile = "/etc/ssh/sshd_config.d/onesystem.conf"
	caKeyFile      = "/etc/ssh/step_user_ca.pub"
	principalsScript = "/usr/local/bin/onesystem-principals.sh"
)

// ConfigureSSHD sets up sshd to trust the step-ca User CA and use AuthorizedPrincipalsCommand.
func ConfigureSSHD(caPublicKey string) error {
	// 1. Write CA public key
	if err := os.WriteFile(caKeyFile, []byte(caPublicKey+"\n"), 0644); err != nil {
		return fmt.Errorf("failed to write CA key: %w", err)
	}
	log.Printf("[agent] Wrote CA public key to %s", caKeyFile)

	// 2. Write AuthorizedPrincipalsCommand script
	script := `#!/bin/bash
# OneSystem Agent: AuthorizedPrincipalsCommand
# Outputs allowed principals for the requested OS user.
# User creation is handled by the agent (not this script).
USER="$1"
echo "$USER"
`
	if err := os.WriteFile(principalsScript, []byte(script), 0755); err != nil {
		return fmt.Errorf("failed to write principals script: %w", err)
	}
	log.Printf("[agent] Wrote principals script to %s", principalsScript)

	// 3. Ensure sshd_config.d directory exists and is included
	os.MkdirAll(sshdConfigDir, 0755)
	mainConfig, _ := os.ReadFile("/etc/ssh/sshd_config")
	if !strings.Contains(string(mainConfig), "Include /etc/ssh/sshd_config.d") {
		f, err := os.OpenFile("/etc/ssh/sshd_config", os.O_APPEND|os.O_WRONLY, 0644)
		if err == nil {
			f.WriteString("\nInclude /etc/ssh/sshd_config.d/*.conf\n")
			f.Close()
		}
	}

	// 4. Write sshd config
	sshdConf := `# OneSystem Agent - SSH CA Configuration
# Auto-generated, do not edit manually
TrustedUserCAKeys /etc/ssh/step_user_ca.pub
AuthorizedPrincipalsCommand /usr/local/bin/onesystem-principals.sh %u
AuthorizedPrincipalsCommandUser root
PasswordAuthentication yes
`
	if err := os.WriteFile(sshdConfigFile, []byte(sshdConf), 0644); err != nil {
		return fmt.Errorf("failed to write sshd config: %w", err)
	}
	log.Printf("[agent] Wrote sshd config to %s", sshdConfigFile)

	// 5. Validate config
	if err := exec.Command("sshd", "-t").Run(); err != nil {
		return fmt.Errorf("sshd config validation failed: %w", err)
	}

	// 6. Restart sshd
	if err := restartSSHD(); err != nil {
		return fmt.Errorf("failed to restart sshd: %w", err)
	}
	log.Println("[agent] sshd restarted with CA trust configuration")

	return nil
}

// CleanupSSHD removes agent-managed sshd configuration.
func CleanupSSHD() {
	os.Remove(sshdConfigFile)
	os.Remove(caKeyFile)
	os.Remove(principalsScript)
	restartSSHD()
	log.Println("[agent] sshd configuration cleaned up")
}

func restartSSHD() error {
	// Try "ssh" first (Ubuntu/Debian), then "sshd" (CentOS/RHEL)
	if err := exec.Command("systemctl", "restart", "ssh").Run(); err == nil {
		return nil
	}
	return exec.Command("systemctl", "restart", "sshd").Run()
}
