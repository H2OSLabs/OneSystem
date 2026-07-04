package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds the application configuration
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	OneAuth  OneAuthConfig
	Secret   SecretConfig
}

// ServerConfig holds server-related configuration
type ServerConfig struct {
	Port int
	Host string
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
}

// OneAuthConfig holds OneAuth integration configuration
type OneAuthConfig struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
}

// SecretConfig holds secret manager configuration
type SecretConfig struct {
	AgePublicKey  string
	AgePrivateKey string
}

// Load loads configuration from environment variables
func Load() (*Config, error) {
	// Load .env file if it exists (ignore error if file doesn't exist)
	_ = godotenv.Load()

	config := &Config{
		Server: ServerConfig{
			Port: getEnvAsInt("SERVER_PORT", 8080),
			Host: getEnv("SERVER_HOST", "0.0.0.0"),
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnvAsInt("DB_PORT", 5432),
			User:     getEnv("DB_USER", "onesystem"),
			Password: getEnv("DB_PASSWORD", ""),
			DBName:   getEnv("DB_NAME", "onesystem"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		OneAuth: OneAuthConfig{
			BaseURL:      getEnv("ONEAUTH_BASE_URL", "http://localhost:4433"),
			ClientID:     getEnv("ONEAUTH_CLIENT_ID", ""),
			ClientSecret: getEnv("ONEAUTH_CLIENT_SECRET", ""),
		},
		Secret: SecretConfig{
			AgePublicKey:  getEnv("AGE_PUBLIC_KEY", ""),
			AgePrivateKey: getEnv("AGE_PRIVATE_KEY", ""),
		},
	}

	// Validate required fields
	if config.Database.Password == "" {
		return nil, fmt.Errorf("DB_PASSWORD is required")
	}

	// Print loaded configuration for debugging
	config.Print()

	return config, nil
}

// Print logs the loaded configuration (sensitive values are masked).
func (c *Config) Print() {
	mask := func(s string) string {
		if len(s) <= 4 {
			return "****"
		}
		return s[:4] + "****"
	}
	fmt.Println("========== Configuration ==========")
	fmt.Printf("  Server:   %s:%d\n", c.Server.Host, c.Server.Port)
	fmt.Printf("  DB:       %s@%s:%d/%s (ssl=%s)\n", c.Database.User, c.Database.Host, c.Database.Port, c.Database.DBName, c.Database.SSLMode)
	fmt.Printf("  OneAuth:  %s (client_id=%s)\n", c.OneAuth.BaseURL, c.OneAuth.ClientID)
	if c.Database.Password != "" {
		fmt.Printf("  DB Pass:  %s\n", mask(c.Database.Password))
	}
	if c.OneAuth.ClientSecret != "" {
		fmt.Printf("  OAuth Secret: %s\n", mask(c.OneAuth.ClientSecret))
	}
	fmt.Println("===================================")
}

// getEnv gets an environment variable with a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvAsInt gets an environment variable as integer with a default value
func getEnvAsInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}
