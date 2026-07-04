// tools/cluster_setup.go — One-shot tool to join LXD nodes into a cluster.
// Usage: go run tools/cluster_setup.go
package main

import (
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type Node struct {
	Name string
	IP   string
}

var nodes = []Node{
	{"tegra-ubuntu-03", "180.152.69.234"},
	{"tegra-ubuntu-04", "180.152.69.238"},
}

const (
	leaderIP    = "180.152.69.206"
	sshUser     = "nvidia"
	certFile    = "client.crt"
	keyFile     = "client.key"
)

var sshPassword = mustEnv("CLUSTER_SSH_PASSWORD")

func main() {
	log.SetFlags(log.Ltime)

	// Step 1: Generate join tokens.
	log.Println("=== Generating join tokens from cluster leader ===")
	tokens := map[string]string{}
	for _, node := range nodes {
		token, err := generateJoinToken(node.Name)
		if err != nil {
			log.Printf("[%s] SKIP token gen: %v", node.Name, err)
			continue
		}
		tokens[node.Name] = token
		log.Printf("[%s] token OK", node.Name)
	}

	// Step 2: Join each node sequentially (cluster DB needs time between joins).
	log.Println("\n=== Joining nodes to cluster (sequential) ===")
	for _, node := range nodes {
		token, ok := tokens[node.Name]
		if !ok {
			log.Printf("[%s] SKIP: no token", node.Name)
			continue
		}

		log.Printf("[%s] joining via SSH %s ...", node.Name, node.IP)
		err := joinNode(node, token)
		if err != nil {
			log.Printf("[%s] FAILED: %v", node.Name, err)
		} else {
			log.Printf("[%s] SUCCESS", node.Name)
		}

		// Wait between joins for cluster DB to stabilize.
		time.Sleep(5 * time.Second)
	}

	// Step 3: Verify cluster.
	log.Println("\n=== Cluster Status ===")
	time.Sleep(3 * time.Second)
	verifyCluster()
}

func mustEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s must be set", name)
	}
	return value
}

func generateJoinToken(serverName string) (string, error) {
	client := newLXDClient()

	body := fmt.Sprintf(`{"server_name":"%s"}`, serverName)
	resp, err := client.Post(
		fmt.Sprintf("https://%s:8443/1.0/cluster/members", leaderIP),
		"application/json",
		strings.NewReader(body),
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Metadata struct {
			Metadata struct {
				Addresses   []string `json:"addresses"`
				Fingerprint string   `json:"fingerprint"`
				Secret      string   `json:"secret"`
				ExpiresAt   string   `json:"expiresAt"`
				ServerName  string   `json:"serverName"`
			} `json:"metadata"`
		} `json:"metadata"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.Error != "" {
		return "", fmt.Errorf("%s", result.Error)
	}

	tokenData := map[string]interface{}{
		"server_name": result.Metadata.Metadata.ServerName,
		"fingerprint": result.Metadata.Metadata.Fingerprint,
		"addresses":   result.Metadata.Metadata.Addresses,
		"secret":      result.Metadata.Metadata.Secret,
		"expires_at":  result.Metadata.Metadata.ExpiresAt,
	}
	tokenJSON, _ := json.Marshal(tokenData)
	return base64.StdEncoding.EncodeToString(tokenJSON), nil
}

func joinNode(node Node, joinToken string) error {
	sshConfig := &ssh.ClientConfig{
		User: sshUser,
		Auth: []ssh.AuthMethod{
			ssh.Password(sshPassword),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	conn, err := ssh.Dial("tcp", node.IP+":22", sshConfig)
	if err != nil {
		return fmt.Errorf("SSH dial: %w", err)
	}
	defer conn.Close()

	// Cluster join preseed (simple — local setup already done by lxd init --auto).
	preseed := fmt.Sprintf(`cluster:
  server_name: %s
  server_address: "%s:8443"
  enabled: true
  member_config: []
  cluster_token: %s
`, node.Name, node.IP, joinToken)

	// Nodes already have LXD installed and initialized. Just join cluster.

	// Step B: Write preseed file (nvidia user can write to /tmp).
	out, err := runSSH(conn, "cat > /tmp/lxd-preseed.yaml", preseed)
	if err != nil {
		return fmt.Errorf("write preseed: %w (%s)", err, out)
	}

	// Step C: Run lxd init --preseed with sudo.
	sudoCmd := fmt.Sprintf("echo '%s' | sudo -S sh -c 'lxd init --preseed < /tmp/lxd-preseed.yaml' 2>&1", sshPassword)
	out, err = runSSH(conn, sudoCmd, "")
	if err != nil {
		return fmt.Errorf("lxd init: %w (%s)", err, out)
	}

	if strings.TrimSpace(out) != "" {
		log.Printf("[%s] output: %s", node.Name, strings.TrimSpace(out))
	}

	// Step C: Cleanup.
	runSSH(conn, "rm -f /tmp/lxd-preseed.yaml", "")

	return nil
}

func runSSH(conn *ssh.Client, command, stdinData string) (string, error) {
	session, err := conn.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	if stdinData != "" {
		session.Stdin = strings.NewReader(stdinData)
	}

	out, err := session.CombinedOutput(command)
	return string(out), err
}

func verifyCluster() {
	client := newLXDClient()
	resp, err := client.Get(fmt.Sprintf("https://%s:8443/1.0/cluster/members?recursion=1", leaderIP))
	if err != nil {
		log.Printf("Failed to query cluster: %v", err)
		return
	}
	defer resp.Body.Close()

	var result struct {
		Metadata []struct {
			ServerName string `json:"server_name"`
			URL        string `json:"url"`
			Status     string `json:"status"`
		} `json:"metadata"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		log.Printf("Failed to decode: %v", err)
		return
	}

	log.Printf("Cluster members: %d", len(result.Metadata))
	for _, m := range result.Metadata {
		log.Printf("  %-20s status=%-10s url=%s", m.ServerName, m.Status, m.URL)
	}
}

func newLXDClient() *http.Client {
	certPEM, _ := os.ReadFile(certFile)
	keyPEM, _ := os.ReadFile(keyFile)
	cert, _ := tls.X509KeyPair(certPEM, keyPEM)
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				Certificates:       []tls.Certificate{cert},
				InsecureSkipVerify: true,
			},
		},
	}
}
