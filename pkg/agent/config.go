package agent

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultConfigPath = "/etc/onesystem/agent.yaml"
	DefaultHeartbeat  = 60 * time.Second
	DefaultTaskPoll   = 5 * time.Second
)

// Config holds the agent configuration, persisted to /etc/onesystem/agent.yaml.
type Config struct {
	Server       string `yaml:"server"`        // OneSystem API Server URL
	MachineToken string `yaml:"machine_token"` // Long-lived auth token
	Namespace    string `yaml:"namespace"`      // Target namespace for resource registration
	NodeName     string `yaml:"node_name"`      // Registered resource name (hostname)
	ResourceID   string `yaml:"resource_id"`    // Registered resource UUID

	// step-ca
	CAURL         string `yaml:"ca_url"`         // step-ca URL
	CAFingerprint string `yaml:"ca_fingerprint"` // CA root fingerprint
	CAPublicKey   string `yaml:"ca_public_key"`  // User CA public key

	// Feature toggles
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval"`
	TaskPollInterval  time.Duration `yaml:"task_poll_interval"`
}

// LoadConfig reads agent config from a YAML file.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	if cfg.HeartbeatInterval == 0 {
		cfg.HeartbeatInterval = DefaultHeartbeat
	}
	if cfg.TaskPollInterval == 0 {
		cfg.TaskPollInterval = DefaultTaskPoll
	}
	return &cfg, nil
}

// Save writes agent config to a YAML file.
func (c *Config) Save(path string) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	if err := os.MkdirAll("/etc/onesystem", 0755); err != nil {
		return fmt.Errorf("failed to create config dir: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	return nil
}
