package secret

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestManager creates a manager with test Age keys
func setupTestManager(t *testing.T) *Manager {
	// Generate test Age keys
	privateKey, publicKey, err := GenerateAgeKey()
	require.NoError(t, err)

	// Create temporary key file
	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "keys.txt")
	err = SaveAgeKey(privateKey, keyFile)
	require.NoError(t, err)

	// Set environment variables for testing
	os.Setenv("SOPS_AGE_KEY_FILE", keyFile)
	os.Setenv("SOPS_AGE_RECIPIENTS", publicKey)

	manager, err := NewManager()
	require.NoError(t, err)
	require.NotNil(t, manager)

	return manager
}

func TestNewManager(t *testing.T) {
	manager := setupTestManager(t)
	assert.NotNil(t, manager)
}

// Test real SOPS+Age encryption
func TestManager_RealSOPSEncrypt(t *testing.T) {
	manager := setupTestManager(t)

	tests := []struct {
		name      string
		plaintext string
		wantEmpty bool
	}{
		{
			name:      "encrypt simple text",
			plaintext: "my-secret-password",
			wantEmpty: false,
		},
		{
			name:      "encrypt empty string",
			plaintext: "",
			wantEmpty: true,
		},
		{
			name:      "encrypt unicode",
			plaintext: "密码123!@#",
			wantEmpty: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encrypted, err := manager.Encrypt(tt.plaintext)
			require.NoError(t, err)

			if tt.wantEmpty {
				assert.Empty(t, encrypted)
			} else {
				assert.NotEmpty(t, encrypted)
				// Verify new SOPS format
				assert.True(t, strings.HasPrefix(encrypted, "ENC[SOPS,"),
					"Expected 'ENC[SOPS,' prefix, got: %s", encrypted[:min(20, len(encrypted))])
				assert.True(t, strings.HasSuffix(encrypted, "]"))
				// Encrypted data should NOT contain plaintext
				assert.NotContains(t, encrypted, tt.plaintext)
			}
		})
	}
}

// Test real SOPS+Age decryption
func TestManager_RealSOPSDecrypt(t *testing.T) {
	manager := setupTestManager(t)

	plaintext := "my-secret-password"
	encrypted, err := manager.Encrypt(plaintext)
	require.NoError(t, err)

	// Verify encryption format
	assert.True(t, strings.HasPrefix(encrypted, "ENC[SOPS,"))

	// Decrypt and verify
	decrypted, err := manager.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

// Test decrypting plaintext (non-encrypted) returns as-is
func TestManager_DecryptPlaintext(t *testing.T) {
	manager := setupTestManager(t)

	plaintext := "not-encrypted-data"
	decrypted, err := manager.Decrypt(plaintext)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

// Test EncryptMap with real SOPS
func TestManager_EncryptMap(t *testing.T) {
	manager := setupTestManager(t)

	input := map[string]string{
		"username": "admin",
		"password": "secret123",
	}

	encrypted, err := manager.EncryptMap(input)
	require.NoError(t, err)
	assert.Len(t, encrypted, 2)

	for key, value := range encrypted {
		strValue, ok := value.(string)
		require.True(t, ok)
		// Verify real SOPS format
		assert.True(t, strings.HasPrefix(strValue, "ENC[SOPS,"),
			"Expected 'ENC[SOPS,' prefix for key %s", key)
		// Encrypted value should NOT match plaintext
		assert.NotEqual(t, input[key], strValue)
	}
}

// Test DecryptMap with real SOPS
func TestManager_DecryptMap(t *testing.T) {
	manager := setupTestManager(t)

	input := map[string]string{
		"username": "admin",
		"password": "secret123",
	}

	encrypted, err := manager.EncryptMap(input)
	require.NoError(t, err)

	decrypted, err := manager.DecryptMap(encrypted)
	require.NoError(t, err)
	assert.Equal(t, input, decrypted)
}

// Test ProcessSecretResource with real SOPS encryption
func TestManager_ProcessSecretResource(t *testing.T) {
	manager := setupTestManager(t)

	resource := map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": map[string]interface{}{
			"name": "my-secret",
		},
		"stringData": map[string]interface{}{
			"username": "admin",
			"password": "secret123",
		},
	}

	err := manager.ProcessSecretResource(resource)
	require.NoError(t, err)

	// stringData should be removed
	_, hasStringData := resource["stringData"]
	assert.False(t, hasStringData)

	// data should be encrypted: 2 user fields + 1 internal __sops__ key
	data, hasData := resource["data"].(map[string]interface{})
	require.True(t, hasData)
	assert.Len(t, data, 3) // username, password, __sops__

	// User-facing fields should be compact ENC[AES256_GCM,...] ciphertexts.
	for key, value := range data {
		if key == "__sops__" {
			// __sops__ holds the SOPS key-wrapping metadata as a map.
			_, isMap := value.(map[string]interface{})
			assert.True(t, isMap, "__sops__ should be a map")
			continue
		}
		strValue, ok := value.(string)
		require.True(t, ok, "Value for key %s should be string", key)
		assert.True(t, strings.HasPrefix(strValue, "ENC[AES256_GCM,"),
			"Value for key %s should be a compact AES256_GCM ciphertext", key)
	}
}

// Test EncryptResourceFile with YAML
func TestManager_EncryptResourceFile(t *testing.T) {
	manager := setupTestManager(t)

	yamlContent := []byte(`apiVersion: v1
kind: Secret
metadata:
  name: test-secret
stringData:
  username: admin
  password: secret123
`)

	encrypted, err := manager.EncryptResourceFile(yamlContent)
	require.NoError(t, err)
	assert.NotEmpty(t, encrypted)

	// Verify SOPS metadata is present
	encryptedStr := string(encrypted)
	assert.Contains(t, encryptedStr, "sops:")
	assert.Contains(t, encryptedStr, "age:")
	assert.Contains(t, encryptedStr, "ENC[")

	// Original plaintext should NOT be present
	assert.NotContains(t, encryptedStr, "username: admin")
	assert.NotContains(t, encryptedStr, "password: secret123")
}

// Test DecryptResourceFile with YAML
func TestManager_DecryptResourceFile(t *testing.T) {
	manager := setupTestManager(t)

	yamlContent := []byte(`apiVersion: v1
kind: Secret
metadata:
  name: test-secret
stringData:
  username: admin
  password: secret123
`)

	// Encrypt first
	encrypted, err := manager.EncryptResourceFile(yamlContent)
	require.NoError(t, err)

	// Decrypt
	decrypted, err := manager.DecryptResourceFile(encrypted)
	require.NoError(t, err)
	assert.NotEmpty(t, decrypted)

	decryptedStr := string(decrypted)

	// Verify decrypted content contains original data
	assert.Contains(t, decryptedStr, "username: admin")
	assert.Contains(t, decryptedStr, "password: secret123")

	// Should NOT contain SOPS metadata
	assert.NotContains(t, decryptedStr, "sops:")
	assert.NotContains(t, decryptedStr, "ENC[")
}

// Test NoOpManager (for testing without real encryption)
func TestNoOpManager_EncryptDecrypt(t *testing.T) {
	manager := NewNoOpManager()

	encrypted, err := manager.Encrypt("my-password")
	require.NoError(t, err)
	assert.Equal(t, "ENC[NOOP,my-password]", encrypted)

	decrypted, err := manager.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, "my-password", decrypted)
}

func TestNoOpManager_FullCoverage(t *testing.T) {
	manager := NewNoOpManager()

	// 1. EncryptMap
	inputMap := map[string]string{
		"k1": "v1",
		"k2": "v2",
	}
	encryptedMap, err := manager.EncryptMap(inputMap)
	require.NoError(t, err)
	assert.Len(t, encryptedMap, 2)
	assert.Equal(t, "ENC[NOOP,v1]", encryptedMap["k1"])

	// 2. DecryptMap
	decryptedMap, err := manager.DecryptMap(encryptedMap)
	require.NoError(t, err)
	assert.Equal(t, inputMap, decryptedMap)

	// DecryptMap mixed types (should stringify non-strings)
	mixedMap := map[string]interface{}{
		"k1": "ENC[NOOP,v1]",
		"k2": 123,
	}
	decryptedMixed, err := manager.DecryptMap(mixedMap)
	require.NoError(t, err)
	assert.Equal(t, "v1", decryptedMixed["k1"])
	assert.Equal(t, "123", decryptedMixed["k2"])

	// 3. ProcessSecretResource
	resource := map[string]interface{}{
		"stringData": map[string]interface{}{
			"foo": "bar",
		},
	}
	err = manager.ProcessSecretResource(resource)
	require.NoError(t, err)
	_, hasStringData := resource["stringData"]
	assert.False(t, hasStringData, "stringData should be removed")
	data := resource["data"].(map[string]interface{})
	assert.Equal(t, "ENC[NOOP,bar]", data["foo"])

	// ProcessSecretResource with existing data
	resource2 := map[string]interface{}{
		"data": map[string]interface{}{
			"existing": "val",
		},
		"stringData": map[string]interface{}{
			"foo": "bar",
		},
	}
	err = manager.ProcessSecretResource(resource2)
	require.NoError(t, err)
	data2 := resource2["data"].(map[string]interface{})
	assert.Equal(t, "val", data2["existing"])
	assert.Equal(t, "ENC[NOOP,bar]", data2["foo"])

	// ProcessSecretResource no stringData
	resource3 := map[string]interface{}{
		"data": map[string]interface{}{},
	}
	err = manager.ProcessSecretResource(resource3)
	require.NoError(t, err) // Should be no-op

	// 4. Encrypt/Decrypt ResourceFile (Passthrough)
	content := []byte("some content")
	encContent, err := manager.EncryptResourceFile(content)
	require.NoError(t, err)
	assert.Equal(t, content, encContent)
	decContent, err := manager.DecryptResourceFile(content)
	require.NoError(t, err)
	assert.Equal(t, content, decContent)
}

func TestManager_ErrorCases(t *testing.T) {
	// Setup a minimal valid environment first to generate a manager if needed,
	// but for NewManager errors we'll mess with env vars.

	t.Run("NewManager_MissingKeyFile", func(t *testing.T) {
		os.Setenv("SOPS_AGE_KEY_FILE", "/non/existent/path/keys.txt")
		m, err := NewManager()
		assert.Error(t, err)
		assert.Nil(t, m)
	})

	t.Run("NewManager_InvalidIdentity", func(t *testing.T) {
		tmpDir := t.TempDir()
		keyFile := filepath.Join(tmpDir, "invalid_key.txt")
		err := os.WriteFile(keyFile, []byte("invalid-content"), 0600)
		require.NoError(t, err)

		os.Setenv("SOPS_AGE_KEY_FILE", keyFile)
		m, err := NewManager()
		assert.Error(t, err)
		assert.Nil(t, m)
	})

	t.Run("NewManager_EmptyKeyFile", func(t *testing.T) {
		tmpDir := t.TempDir()
		keyFile := filepath.Join(tmpDir, "empty_key.txt")
		err := os.WriteFile(keyFile, []byte(""), 0600)
		require.NoError(t, err)

		os.Setenv("SOPS_AGE_KEY_FILE", keyFile)
		m, err := NewManager()
		assert.Error(t, err)
		assert.Nil(t, m)
	})

	// For method error cases, we need a valid manager
	manager := setupTestManager(t)

	t.Run("Decrypt_InvalidFormat", func(t *testing.T) {
		// Valid prefix but invalid payload
		_, err := manager.Decrypt("ENC[SOPS,invalid-base64]]")
		assert.Error(t, err)
	})

	t.Run("Decrypt_NoBranches", func(t *testing.T) {
		// This is hard to craft without a valid encrypted string that somehow decrypts to empty branches.
		// Skipping specifically triggering "no branches" via simple string manipulation might be hard due to SOPS integrity checks.
	})

	t.Run("ProcessSecretResource_NoStringData", func(t *testing.T) {
		res := map[string]interface{}{}
		err := manager.ProcessSecretResource(res)
		assert.NoError(t, err)
	})

	t.Run("ProcessSecretResource_InvalidStringDataValue", func(t *testing.T) {
		// If all stringData values are non-string, nothing to encrypt: no data map created.
		res := map[string]interface{}{
			"stringData": map[string]interface{}{
				"bad": 123,
			},
		}
		err := manager.ProcessSecretResource(res)
		assert.NoError(t, err)
		// stringData is removed but data is not created (no encryptable values).
		_, hasStringData := res["stringData"]
		assert.False(t, hasStringData)
		_, hasData := res["data"]
		assert.False(t, hasData)
	})

	t.Run("EncryptResourceFile_InvalidYAML", func(t *testing.T) {
		_, err := manager.EncryptResourceFile([]byte("invalid: yaml: :"))
		assert.Error(t, err)
	})

	t.Run("EncryptResourceFile_NotSecret", func(t *testing.T) {
		content := []byte(`
apiVersion: v1
kind: ConfigMap
metadata:
  name: test
data:
  key: value
`)
		res, err := manager.EncryptResourceFile(content)
		assert.NoError(t, err)
		assert.Equal(t, content, res)
	})

	t.Run("DecryptResourceFile_NotSops", func(t *testing.T) {
		content := []byte("plain text content")
		res, err := manager.DecryptResourceFile(content)
		assert.NoError(t, err)
		assert.Equal(t, content, res)
	})

	t.Run("DecryptResourceFile_FailDecrypt", func(t *testing.T) {
		// Has "sops:" string but not valid sops file
		content := []byte("sops: true\ninvalid content")
		_, err := manager.DecryptResourceFile(content)
		assert.Error(t, err)
	})

}

// Test GenerateAgeKey
func TestGenerateAgeKey(t *testing.T) {
	privateKey, publicKey, err := GenerateAgeKey()
	require.NoError(t, err)

	// Verify key format
	assert.True(t, strings.HasPrefix(privateKey, "AGE-SECRET-KEY-"))
	assert.True(t, strings.HasPrefix(publicKey, "age1"))

	// Verify keys are different
	assert.NotEqual(t, privateKey, publicKey)

	// Verify keys can be used for encryption/decryption
	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "test-keys.txt")
	err = SaveAgeKey(privateKey, keyFile)
	require.NoError(t, err)

	os.Setenv("SOPS_AGE_KEY_FILE", keyFile)
	os.Setenv("SOPS_AGE_RECIPIENTS", publicKey)

	manager, err := NewManager()
	require.NoError(t, err)

	// Test encryption/decryption with generated keys
	plaintext := "test-message"
	encrypted, err := manager.Encrypt(plaintext)
	require.NoError(t, err)

	decrypted, err := manager.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

// Test SaveAgeKey
func TestSaveAgeKey(t *testing.T) {
	privateKey, _, err := GenerateAgeKey()
	require.NoError(t, err)

	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "test-keys.txt")

	err = SaveAgeKey(privateKey, keyFile)
	require.NoError(t, err)

	// Verify file exists
	_, err = os.Stat(keyFile)
	require.NoError(t, err)

	// Verify file content
	content, err := os.ReadFile(keyFile)
	require.NoError(t, err)
	assert.Contains(t, string(content), privateKey)

	// Verify file permissions (Unix only - skip on Windows)
	if os.PathSeparator == '/' {
		info, err := os.Stat(keyFile)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
}

// Test SaveAgeKey creates directory if not exists
func TestSaveAgeKey_CreateDirectory(t *testing.T) {
	privateKey, _, err := GenerateAgeKey()
	require.NoError(t, err)

	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "nested", "dir", "keys.txt")

	err = SaveAgeKey(privateKey, keyFile)
	require.NoError(t, err)

	// Verify file exists
	_, err = os.Stat(keyFile)
	require.NoError(t, err)
}

// Test GenerateRandomPassword
func TestGenerateRandomPassword(t *testing.T) {
	tests := []struct {
		name   string
		length int
	}{
		{"short password", 8},
		{"medium password", 16},
		{"long password", 32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			password, err := GenerateRandomPassword(tt.length)
			require.NoError(t, err)
			assert.Len(t, password, tt.length)

			const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
			for _, char := range password {
				assert.Contains(t, charset, string(char))
			}
		})
	}
}

// Test encryption/decryption with special characters
func TestManager_SpecialCharacters(t *testing.T) {
	manager := setupTestManager(t)

	tests := []string{
		"password with spaces",
		"password!@#$%^&*()",
		"password\nwith\nnewlines",
		"password\twith\ttabs",
		"password\"with'quotes",
		"密码中文特殊字符！@#￥%",
	}

	for _, plaintext := range tests {
		t.Run(plaintext, func(t *testing.T) {
			encrypted, err := manager.Encrypt(plaintext)
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(encrypted, "ENC[SOPS,"))

			decrypted, err := manager.Decrypt(encrypted)
			require.NoError(t, err)
			assert.Equal(t, plaintext, decrypted)
		})
	}
}

// Test multiple recipients (if supported in future)
func TestManager_MultipleRecipients(t *testing.T) {
	// Generate two key pairs
	privateKey1, publicKey1, err := GenerateAgeKey()
	require.NoError(t, err)

	_, publicKey2, err := GenerateAgeKey()
	require.NoError(t, err)

	// Setup manager with first key
	tmpDir := t.TempDir()
	keyFile := filepath.Join(tmpDir, "keys.txt")
	err = SaveAgeKey(privateKey1, keyFile)
	require.NoError(t, err)

	// Set multiple recipients
	os.Setenv("SOPS_AGE_KEY_FILE", keyFile)
	os.Setenv("SOPS_AGE_RECIPIENTS", publicKey1+","+publicKey2)

	manager, err := NewManager()
	require.NoError(t, err)

	// Encrypt with multiple recipients
	plaintext := "multi-recipient-secret"
	encrypted, err := manager.Encrypt(plaintext)
	require.NoError(t, err)

	// Decrypt with first key
	decrypted, err := manager.Decrypt(encrypted)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

// Helper function
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
