package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Config represents the CLI configuration
type Config struct {
	CurrentContext string             `json:"current_context"`
	Contexts       map[string]Context `json:"contexts"`
}

// Context represents a OneSystem context
type Context struct {
	Server       string                 `json:"server"`      // OneSystem API Server
	OneAuthURL   string                 `json:"oneauth_url"` // OneAuth 统一入口 (代理 Hydra + Kratos)
	AccessToken  string                 `json:"access_token"`
	RefreshToken string                 `json:"refresh_token"`
	SessionToken string                 `json:"session_token,omitempty"`
	ClientID     string                 `json:"client_id,omitempty"`
	User         string                 `json:"user"`
	ExpiresAt    int64                  `json:"expires_at,omitempty"` // Token expiration timestamp
	Extra        map[string]interface{} `json:"extra,omitempty"`      // Additional settings (e.g. namespace)
}

// GetConfigPath returns the path to the CLI config file
func GetConfigPath() (string, error) {
	if envPath := os.Getenv("ONESYSTEM_CONFIG"); envPath != "" {
		return envPath, nil
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	configDir := filepath.Join(homeDir, ".one")
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create config directory: %w", err)
	}

	return filepath.Join(configDir, "config.json"), nil
}

// LoadConfig loads the CLI configuration
func LoadConfig() (*Config, error) {
	configPath, err := GetConfigPath()
	if err != nil {
		return nil, err
	}

	// If config doesn't exist, return empty config
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return &Config{
			Contexts: make(map[string]Context),
		}, nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if config.Contexts == nil {
		config.Contexts = make(map[string]Context)
	}

	return &config, nil
}

// SaveConfig saves the CLI configuration
func SaveConfig(config *Config) error {
	configPath, err := GetConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// GetCurrentContext returns the current context
func (c *Config) GetCurrentContext() (*Context, error) {
	if c.CurrentContext == "" {
		return nil, fmt.Errorf("no current context set, please login first")
	}

	ctx, ok := c.Contexts[c.CurrentContext]
	if !ok {
		return nil, fmt.Errorf("current context %s not found", c.CurrentContext)
	}

	return &ctx, nil
}

// SetContext sets or updates a context
func (c *Config) SetContext(name string, ctx Context) {
	c.Contexts[name] = ctx
	c.CurrentContext = name
}

// DeleteContext deletes a context
func (c *Config) DeleteContext(name string) error {
	if _, ok := c.Contexts[name]; !ok {
		return fmt.Errorf("context %s not found", name)
	}

	delete(c.Contexts, name)

	if c.CurrentContext == name {
		c.CurrentContext = ""
	}

	return nil
}

// Save saves the config to disk
func (c *Config) Save() error {
	return SaveConfig(c)
}
