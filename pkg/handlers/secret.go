package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/h2os/onesystem/pkg/secret"
)

// SecretHandler handles secret-related requests
type SecretHandler struct {
	secretManager interface {
		Encrypt(plaintext string) (string, error)
		Decrypt(ciphertext string) (string, error)
		EncryptMap(data map[string]string) (map[string]interface{}, error)
		DecryptMap(data map[string]interface{}) (map[string]string, error)
	}
}

// NewSecretHandler creates a new secret handler
func NewSecretHandler(secretManager interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
	EncryptMap(data map[string]string) (map[string]interface{}, error)
	DecryptMap(data map[string]interface{}) (map[string]string, error)
}) *SecretHandler {
	return &SecretHandler{
		secretManager: secretManager,
	}
}

// EncryptRequest represents an encryption request
type EncryptRequest struct {
	Data string `json:"data" binding:"required"`
}

// EncryptResponse represents an encryption response
type EncryptResponse struct {
	EncryptedData string `json:"encrypted_data"`
}

// Encrypt handles POST /secrets/encrypt
func (h *SecretHandler) Encrypt(c *gin.Context) {
	var req EncryptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: data required"})
		return
	}

	encrypted, err := h.secretManager.Encrypt(req.Data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to encrypt data"})
		return
	}

	c.JSON(http.StatusOK, EncryptResponse{
		EncryptedData: encrypted,
	})
}

// DecryptRequest represents a decryption request
type DecryptRequest struct {
	EncryptedData string `json:"encrypted_data" binding:"required"`
}

// DecryptResponse represents a decryption response
type DecryptResponse struct {
	Data string `json:"data"`
}

// Decrypt handles POST /secrets/decrypt
func (h *SecretHandler) Decrypt(c *gin.Context) {
	var req DecryptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request: encrypted_data required"})
		return
	}

	// Check permissions (admin or owner only)
	userRole, _ := c.Get("user_role")
	if userRole != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only admin can decrypt secrets"})
		return
	}

	decrypted, err := h.secretManager.Decrypt(req.EncryptedData)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to decrypt data"})
		return
	}

	c.JSON(http.StatusOK, DecryptResponse{
		Data: decrypted,
	})
}

// GeneratePasswordRequest represents a password generation request
type GeneratePasswordRequest struct {
	Length int `json:"length"`
}

// GeneratePasswordResponse represents a password generation response
type GeneratePasswordResponse struct {
	Password string `json:"password"`
}

// GeneratePassword handles POST /secrets/generate-password
func (h *SecretHandler) GeneratePassword(c *gin.Context) {
	var req GeneratePasswordRequest
	if err := c.ShouldBindJSON(&req); err == nil && req.Length > 0 {
		// Use specified length
	} else {
		req.Length = 16 // Default length
	}

	if req.Length < 8 || req.Length > 128 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password length must be between 8 and 128"})
		return
	}

	password, err := secret.GenerateRandomPassword(req.Length)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate password"})
		return
	}

	c.JSON(http.StatusOK, GeneratePasswordResponse{
		Password: password,
	})
}

// GenerateKeyPairResponse represents a key pair generation response
type GenerateKeyPairResponse struct {
	Message string `json:"message"`
	Command string `json:"command"`
}

// GenerateKeyPair handles POST /secrets/generate-keypair
// Note: With SOPS, key generation should be done using external tools
func (h *SecretHandler) GenerateKeyPair(c *gin.Context) {
	// Only admin can access this endpoint
	userRole, _ := c.Get("user_role")
	if userRole != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only admin can access key generation"})
		return
	}

	// Return instructions for generating SOPS keys
	c.JSON(http.StatusOK, GenerateKeyPairResponse{
		Message: "SOPS uses external key management. Please use one of the following methods:",
		Command: "age-keygen -o age-key.txt  # For Age backend\n" +
			"OR configure AWS KMS, GCP KMS, or Azure Key Vault",
	})
}
