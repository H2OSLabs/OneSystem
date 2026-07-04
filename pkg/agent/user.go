package agent

import (
	"fmt"
	"log"
	"os/exec"
	"os/user"
	"strings"
)

// EnsureUser creates an OS user if it doesn't exist.
func EnsureUser(username string) error {
	// Skip system users
	switch username {
	case "root", "nobody", "daemon", "sshd":
		return nil
	}

	// Check if user exists
	if _, err := user.Lookup(username); err == nil {
		return nil // already exists
	}

	// Create user
	cmd := exec.Command("useradd", "-m", "-s", "/bin/bash", username)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("useradd failed: %w (output: %s)", err, strings.TrimSpace(string(out)))
	}

	// Create ssh-users group if not exists, add user
	exec.Command("groupadd", "-f", "ssh-users").Run()
	exec.Command("usermod", "-aG", "ssh-users", username).Run()

	log.Printf("[agent] Created OS user: %s", username)
	return nil
}

// DeleteUser removes an OS user and their home directory.
func DeleteUser(username string) error {
	switch username {
	case "root", "nobody", "daemon", "sshd":
		return fmt.Errorf("cannot delete system user: %s", username)
	}

	if _, err := user.Lookup(username); err != nil {
		return nil // doesn't exist
	}

	// Kill user processes first
	exec.Command("killall", "-u", username).Run()

	cmd := exec.Command("userdel", "-r", username)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("userdel failed: %w (output: %s)", err, strings.TrimSpace(string(out)))
	}

	log.Printf("[agent] Deleted OS user: %s", username)
	return nil
}

// ListManagedUsers returns users in the ssh-users group (created by agent).
func ListManagedUsers() []string {
	out, err := exec.Command("getent", "group", "ssh-users").Output()
	if err != nil {
		return nil
	}
	// Format: ssh-users:x:1008:testuser,alice
	parts := strings.SplitN(strings.TrimSpace(string(out)), ":", 4)
	if len(parts) < 4 || parts[3] == "" {
		return nil
	}
	return strings.Split(parts[3], ",")
}
