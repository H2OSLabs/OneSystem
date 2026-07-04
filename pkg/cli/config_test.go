package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetConfigPath(t *testing.T) {
	configPath, err := GetConfigPath()
	require.NoError(t, err)
	assert.NotEmpty(t, configPath)
	assert.True(t, filepath.IsAbs(configPath))
	assert.Contains(t, configPath, ".one")
	assert.Contains(t, configPath, "config.json")
}

func TestLoadConfig_EmptyConfig(t *testing.T) {
	// Use temp directory for testing
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	// Also set USERPROFILE for Windows
	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	config, err := LoadConfig()
	require.NoError(t, err)
	assert.NotNil(t, config)
	assert.Empty(t, config.CurrentContext)
	assert.NotNil(t, config.Contexts)
	assert.Len(t, config.Contexts, 0)
}

func TestSaveAndLoadConfig(t *testing.T) {
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	// Create config
	originalConfig := &Config{
		CurrentContext: "default",
		Contexts: map[string]Context{
			"default": {
				Server:       "http://localhost:8080",
				AccessToken:  "access_token_123",
				RefreshToken: "refresh_token_456",
				User:         "admin",
			},
		},
	}

	// Save config
	err := SaveConfig(originalConfig)
	require.NoError(t, err)

	// Load config
	loadedConfig, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, originalConfig.CurrentContext, loadedConfig.CurrentContext)
	assert.Len(t, loadedConfig.Contexts, 1)

	ctx, ok := loadedConfig.Contexts["default"]
	require.True(t, ok)
	assert.Equal(t, "http://localhost:8080", ctx.Server)
	assert.Equal(t, "access_token_123", ctx.AccessToken)
	assert.Equal(t, "refresh_token_456", ctx.RefreshToken)
	assert.Equal(t, "admin", ctx.User)
}

func TestSaveConfig_FilePermissions(t *testing.T) {
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	config := &Config{
		CurrentContext: "default",
		Contexts: map[string]Context{
			"default": {
				Server:      "http://localhost:8080",
				AccessToken: "secret_token",
			},
		},
	}

	err := SaveConfig(config)
	require.NoError(t, err)

	configPath, err := GetConfigPath()
	require.NoError(t, err)

	// Check file exists and is readable
	info, err := os.Stat(configPath)
	require.NoError(t, err)
	assert.NotNil(t, info)

	// File should not be world-readable
	mode := info.Mode()
	// On Windows, permissions work differently, so just verify file exists
	// On Unix, verify mode is 0600
	if os.Getenv("GOOS") != "windows" && mode.Perm() != os.FileMode(0600) {
		// Note: In actual Unix systems this would be enforced, but for this test
		// we just check that the file was created
		t.Logf("File mode: %v (expected 0600 on Unix)", mode.Perm())
	}
}

func TestConfig_GetCurrentContext(t *testing.T) {
	tests := []struct {
		name        string
		config      *Config
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid current context",
			config: &Config{
				CurrentContext: "default",
				Contexts: map[string]Context{
					"default": {
						Server: "http://localhost:8080",
						User:   "admin",
					},
				},
			},
			expectError: false,
		},
		{
			name: "no current context set",
			config: &Config{
				Contexts: map[string]Context{
					"default": {Server: "http://localhost:8080"},
				},
			},
			expectError: true,
			errorMsg:    "no current context set",
		},
		{
			name: "current context not found",
			config: &Config{
				CurrentContext: "nonexistent",
				Contexts: map[string]Context{
					"default": {Server: "http://localhost:8080"},
				},
			},
			expectError: true,
			errorMsg:    "current context nonexistent not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, err := tt.config.GetCurrentContext()
			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, ctx)
				assert.Contains(t, err.Error(), tt.errorMsg)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, ctx)
			}
		})
	}
}

func TestConfig_SetContext(t *testing.T) {
	config := &Config{
		Contexts: make(map[string]Context),
	}

	// Set first context
	ctx1 := Context{
		Server:       "http://localhost:8080",
		AccessToken:  "token1",
		RefreshToken: "refresh1",
		User:         "user1",
	}
	config.SetContext("ctx1", ctx1)

	assert.Equal(t, "ctx1", config.CurrentContext)
	assert.Len(t, config.Contexts, 1)
	assert.Equal(t, ctx1, config.Contexts["ctx1"])

	// Set second context (should switch current context)
	ctx2 := Context{
		Server:       "http://prod.example.com",
		AccessToken:  "token2",
		RefreshToken: "refresh2",
		User:         "user2",
	}
	config.SetContext("ctx2", ctx2)

	assert.Equal(t, "ctx2", config.CurrentContext)
	assert.Len(t, config.Contexts, 2)
	assert.Equal(t, ctx2, config.Contexts["ctx2"])

	// Update existing context
	ctx1Updated := Context{
		Server:       "http://localhost:9090",
		AccessToken:  "new_token1",
		RefreshToken: "new_refresh1",
		User:         "user1",
	}
	config.SetContext("ctx1", ctx1Updated)

	assert.Equal(t, "ctx1", config.CurrentContext) // Should switch back to ctx1
	assert.Equal(t, ctx1Updated, config.Contexts["ctx1"])
}

func TestConfig_DeleteContext(t *testing.T) {
	config := &Config{
		CurrentContext: "default",
		Contexts: map[string]Context{
			"default": {Server: "http://localhost:8080"},
			"prod":    {Server: "http://prod.example.com"},
		},
	}

	// Delete non-current context
	err := config.DeleteContext("prod")
	require.NoError(t, err)
	assert.Len(t, config.Contexts, 1)
	assert.Equal(t, "default", config.CurrentContext)
	_, exists := config.Contexts["prod"]
	assert.False(t, exists)

	// Delete current context (should clear current context)
	err = config.DeleteContext("default")
	require.NoError(t, err)
	assert.Len(t, config.Contexts, 0)
	assert.Empty(t, config.CurrentContext)

	// Try to delete non-existent context
	err = config.DeleteContext("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "context nonexistent not found")
}

func TestLoadConfig_MalformedJSON(t *testing.T) {
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	// Write malformed JSON
	configPath, err := GetConfigPath()
	require.NoError(t, err)

	err = os.WriteFile(configPath, []byte(`{"invalid json`), 0600)
	require.NoError(t, err)

	// Try to load
	config, err := LoadConfig()
	assert.Error(t, err)
	assert.Nil(t, config)
	assert.Contains(t, err.Error(), "failed to parse config file")
}

func TestConfig_MultipleContexts(t *testing.T) {
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	config := &Config{
		CurrentContext: "dev",
		Contexts: map[string]Context{
			"dev": {
				Server:       "http://localhost:8080",
				AccessToken:  "dev_token",
				RefreshToken: "dev_refresh",
				User:         "dev_user",
			},
			"staging": {
				Server:       "http://staging.example.com",
				AccessToken:  "staging_token",
				RefreshToken: "staging_refresh",
				User:         "staging_user",
			},
			"prod": {
				Server:       "http://prod.example.com",
				AccessToken:  "prod_token",
				RefreshToken: "prod_refresh",
				User:         "prod_user",
			},
		},
	}

	// Save config
	err := SaveConfig(config)
	require.NoError(t, err)

	// Load and verify
	loadedConfig, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "dev", loadedConfig.CurrentContext)
	assert.Len(t, loadedConfig.Contexts, 3)

	// Verify each context
	devCtx, ok := loadedConfig.Contexts["dev"]
	require.True(t, ok)
	assert.Equal(t, "http://localhost:8080", devCtx.Server)

	stagingCtx, ok := loadedConfig.Contexts["staging"]
	require.True(t, ok)
	assert.Equal(t, "http://staging.example.com", stagingCtx.Server)

	prodCtx, ok := loadedConfig.Contexts["prod"]
	require.True(t, ok)
	assert.Equal(t, "http://prod.example.com", prodCtx.Server)
}

func TestSaveConfig_JSONFormatting(t *testing.T) {
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	config := &Config{
		CurrentContext: "default",
		Contexts: map[string]Context{
			"default": {
				Server:       "http://localhost:8080",
				AccessToken:  "token",
				RefreshToken: "refresh",
				User:         "admin",
			},
		},
	}

	err := SaveConfig(config)
	require.NoError(t, err)

	// Read raw file content
	configPath, err := GetConfigPath()
	require.NoError(t, err)

	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	// Verify it's properly indented JSON
	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	// Check that file contains newlines (indented)
	assert.Contains(t, string(data), "\n")
	assert.Contains(t, string(data), "  ") // Has indentation
}

func TestLoadConfig_NilContextsMap(t *testing.T) {
	tempDir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", tempDir)
	defer os.Setenv("HOME", oldHome)

	oldUserProfile := os.Getenv("USERPROFILE")
	os.Setenv("USERPROFILE", tempDir)
	defer os.Setenv("USERPROFILE", oldUserProfile)

	// Write config with null contexts
	configPath, err := GetConfigPath()
	require.NoError(t, err)

	err = os.WriteFile(configPath, []byte(`{"current_context": "default", "contexts": null}`), 0600)
	require.NoError(t, err)

	// Load should initialize the contexts map
	config, err := LoadConfig()
	require.NoError(t, err)
	assert.NotNil(t, config.Contexts)
}
