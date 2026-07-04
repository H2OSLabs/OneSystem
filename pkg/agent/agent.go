package agent

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"time"
)

const Version = "0.1.0"

// Agent is the main agent process that runs on each managed node.
type Agent struct {
	config *Config
	client *APIClient
	ctx    context.Context
	cancel context.CancelFunc
}

// New creates a new Agent from config.
func New(cfg *Config) *Agent {
	ctx, cancel := context.WithCancel(context.Background())
	client := NewAPIClient(cfg.Server, cfg.MachineToken, "MachineToken")
	return &Agent{
		config: cfg,
		client: client,
		ctx:    ctx,
		cancel: cancel,
	}
}

// Run starts the agent main loop (heartbeat + task polling).
func (a *Agent) Run() error {
	log.Printf("[agent] Starting OneSystem Agent v%s", Version)
	log.Printf("[agent] Server: %s", a.config.Server)
	log.Printf("[agent] Node: %s", a.config.NodeName)

	// Start heartbeat loop
	go a.heartbeatLoop()

	// Start task polling loop
	go a.taskLoop()

	// Start session upload loop
	go a.sessionUploadLoop()

	// Start host certificate renewal loop
	go a.hostCertRenewalLoop()

	// Block until context is cancelled
	<-a.ctx.Done()
	log.Println("[agent] Shutting down")
	return nil
}

// Stop gracefully stops the agent.
func (a *Agent) Stop() {
	a.cancel()
}

// Install performs first-time agent setup: register, configure sshd, create systemd service.
func Install(serverURL, bootstrapToken, namespace string) error {
	log.Println("[agent] Starting installation...")

	// 1. Collect hardware info
	log.Println("[agent] Collecting hardware info...")
	hw := CollectHardwareInfo()
	log.Printf("[agent] Hostname: %s, CPU: %s, RAM: %d MB, Disk: %d GB",
		hw.Hostname, hw.CPU, hw.MemoryMB, hw.DiskGB)

	// 2. Register with API server
	log.Println("[agent] Registering with API server...")
	client := NewAPIClient(serverURL, bootstrapToken, "BootstrapToken")
	resp, err := client.Register(RegisterRequest{
		Hostname:  hw.Hostname,
		Namespace: namespace,
		Hardware:  hw,
	})
	if err != nil {
		return fmt.Errorf("registration failed: %w", err)
	}
	log.Printf("[agent] Registered! Resource ID: %s", resp.ResourceID)

	// 3. Configure sshd with CA trust
	if resp.CAPublicKey != "" {
		log.Println("[agent] Configuring sshd CA trust...")
		if err := ConfigureSSHD(resp.CAPublicKey); err != nil {
			log.Printf("[agent] Warning: sshd configuration failed: %v", err)
		}
	}

	// 4. Save config
	cfg := &Config{
		Server:            serverURL,
		MachineToken:      resp.MachineToken,
		Namespace:         namespace,
		NodeName:          hw.Hostname,
		ResourceID:        resp.ResourceID,
		CAURL:             resp.CAURL,
		CAFingerprint:     resp.CAFingerprint,
		CAPublicKey:       resp.CAPublicKey,
		HeartbeatInterval: DefaultHeartbeat,
		TaskPollInterval:  DefaultTaskPoll,
	}
	if err := cfg.Save(DefaultConfigPath); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}
	log.Printf("[agent] Config saved to %s", DefaultConfigPath)

	// 5. Install systemd service
	if err := installSystemdService(); err != nil {
		log.Printf("[agent] Warning: systemd service installation failed: %v", err)
		log.Println("[agent] You can start the agent manually: onesystem-agent run")
	} else {
		log.Println("[agent] systemd service installed and started")
	}

	log.Println("[agent] Installation complete!")
	return nil
}

// Uninstall removes the agent: stop service, cleanup sshd, remove config.
func Uninstall() {
	log.Println("[agent] Uninstalling...")

	// Stop and disable service
	exec.Command("systemctl", "stop", "onesystem-agent").Run()
	exec.Command("systemctl", "disable", "onesystem-agent").Run()
	os.Remove("/etc/systemd/system/onesystem-agent.service")
	exec.Command("systemctl", "daemon-reload").Run()

	// Cleanup sshd
	CleanupSSHD()

	// Remove config (keep binary for re-install)
	os.Remove(DefaultConfigPath)

	log.Println("[agent] Uninstalled. Binary not removed — delete manually if needed.")
}

// heartbeatLoop sends periodic heartbeats to the API server.
func (a *Agent) heartbeatLoop() {
	// Send first heartbeat immediately
	a.sendHeartbeat()

	ticker := time.NewTicker(a.config.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.sendHeartbeat()
		case <-a.ctx.Done():
			return
		}
	}
}

func (a *Agent) sendHeartbeat() {
	status := collectNodeStatus()
	if err := a.client.Heartbeat(status); err != nil {
		log.Printf("[agent] Heartbeat failed: %v", err)
	}
}

// taskLoop polls for and executes tasks from the API server.
func (a *Agent) taskLoop() {
	ticker := time.NewTicker(a.config.TaskPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.processTasks()
		case <-a.ctx.Done():
			return
		}
	}
}

func (a *Agent) processTasks() {
	tasks, err := a.client.GetTasks()
	if err != nil {
		// Don't log on every poll failure to avoid noise
		return
	}

	for _, task := range tasks {
		log.Printf("[agent] Executing task %s: %s", task.ID, task.Type)
		status, msg := a.executeTask(task)
		if err := a.client.CompleteTask(task.ID, status, msg); err != nil {
			log.Printf("[agent] Failed to report task %s completion: %v", task.ID, err)
		}
	}
}

func (a *Agent) executeTask(task Task) (string, string) {
	switch task.Type {
	case "ensure_user":
		username := task.Params["username"]
		if username == "" {
			return "failed", "missing username parameter"
		}
		if err := EnsureUser(username); err != nil {
			return "failed", err.Error()
		}
		return "completed", fmt.Sprintf("user %s ensured", username)

	case "delete_user":
		username := task.Params["username"]
		if username == "" {
			return "failed", "missing username parameter"
		}
		if err := DeleteUser(username); err != nil {
			return "failed", err.Error()
		}
		return "completed", fmt.Sprintf("user %s deleted", username)

	case "exec_command":
		command := task.Params["command"]
		if command == "" {
			return "failed", "missing command parameter"
		}
		timeout := 30 * time.Second
		if t, ok := task.Params["timeout"]; ok {
			if d, err := time.ParseDuration(t); err == nil {
				timeout = d
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", "-c", command)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return "failed", fmt.Sprintf("error: %v\noutput: %s", err, string(output))
		}
		return "completed", string(output)

	default:
		return "failed", fmt.Sprintf("unknown task type: %s", task.Type)
	}
}

func collectNodeStatus() NodeStatus {
	return CollectNodeStatus()
}

func installSystemdService() error {
	// Find our own binary path
	binPath, err := os.Executable()
	if err != nil {
		binPath = "/usr/local/bin/onesystem-agent"
	}

	unit := fmt.Sprintf(`[Unit]
Description=OneSystem Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s run --config %s
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
`, binPath, DefaultConfigPath)

	if err := os.WriteFile("/etc/systemd/system/onesystem-agent.service", []byte(unit), 0644); err != nil {
		return err
	}
	if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
		return err
	}
	if err := exec.Command("systemctl", "enable", "onesystem-agent").Run(); err != nil {
		return err
	}
	return exec.Command("systemctl", "start", "onesystem-agent").Run()
}
