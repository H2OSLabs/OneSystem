package secret

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	sopsage "github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/decrypt"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/stores/yaml"
	goyaml "gopkg.in/yaml.v3"
)

// Manager handles secret encryption and decryption using SOPS with Age backend
type Manager struct {
	ageKey     *age.X25519Identity // Age private key for decryption
	recipients []age.Recipient     // Age public keys for encryption
}

// NewManager creates a new SOPS-based secret manager
// It reads Age key from SOPS_AGE_KEY_FILE environment variable or ~/.sops/age/keys.txt
func NewManager() (*Manager, error) {
	// Get Age key file path from environment or default location
	keyFile := os.Getenv("SOPS_AGE_KEY_FILE")
	if keyFile == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}
		keyFile = filepath.Join(homeDir, ".sops", "age", "keys.txt")
	}

	// Read Age private key
	keyData, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read Age key file %s: %w (hint: run 'age-keygen -o %s')", keyFile, err, keyFile)
	}

	// Parse Age identities (private keys)
	identities, err := age.ParseIdentities(strings.NewReader(string(keyData)))
	if err != nil {
		return nil, fmt.Errorf("failed to parse Age key: %w", err)
	}

	if len(identities) == 0 {
		return nil, fmt.Errorf("no Age identities found in %s", keyFile)
	}

	// Get the first identity
	identity, ok := identities[0].(*age.X25519Identity)
	if !ok {
		return nil, fmt.Errorf("invalid Age identity type")
	}

	// Get Age recipients from environment variable
	recipientsEnv := os.Getenv("SOPS_AGE_RECIPIENTS")
	var recipients []age.Recipient

	if recipientsEnv != "" {
		// Parse comma-separated recipients
		for _, recipientStr := range strings.Split(recipientsEnv, ",") {
			recipientStr = strings.TrimSpace(recipientStr)
			if recipientStr == "" {
				continue
			}
			recipient, err := age.ParseX25519Recipient(recipientStr)
			if err != nil {
				return nil, fmt.Errorf("failed to parse Age recipient %s: %w", recipientStr, err)
			}
			recipients = append(recipients, recipient)
		}
	}

	// If no recipients specified, use the public key from the identity
	if len(recipients) == 0 {
		recipients = []age.Recipient{identity.Recipient()}
	}

	return &Manager{
		ageKey:     identity,
		recipients: recipients,
	}, nil
}

// Encrypt encrypts a single string value using SOPS/Age
// For inline string encryption, we create a simple SOPS structure
func (m *Manager) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	// Create a simple data structure for encryption
	data := map[string]interface{}{
		"value": plaintext,
	}

	// Convert to YAML
	yamlData, err := goyaml.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("failed to marshal data: %w", err)
	}

	// Create SOPS tree using YAML store
	store := yaml.Store{}
	branches, err := store.LoadPlainFile(yamlData)
	if err != nil {
		return "", fmt.Errorf("failed to load data into SOPS tree: %w", err)
	}

	tree := sops.Tree{
		Branches: branches,
	}

	// Create Age master key from recipients
	var ageKeys []sopsage.MasterKey
	for _, recipient := range m.recipients {
		// Get recipient string representation
		recipientStr := fmt.Sprintf("%s", recipient)
		ageKeys = append(ageKeys, sopsage.MasterKey{
			Recipient: recipientStr,
		})
	}

	// Set up key groups
	var keyGroup sops.KeyGroup
	for _, key := range ageKeys {
		keyGroup = append(keyGroup, &key)
	}
	tree.Metadata.KeyGroups = []sops.KeyGroup{keyGroup}

	// Generate data key
	dataKey, errs := tree.GenerateDataKeyWithKeyServices([]keyservice.KeyServiceClient{
		keyservice.NewLocalClient(),
	})
	if len(errs) > 0 {
		return "", fmt.Errorf("failed to generate data key: %v", errs[0])
	}

	// Encrypt the tree
	cipher := aes.NewCipher()
	if err := common.EncryptTree(common.EncryptTreeOpts{
		Tree:    &tree,
		Cipher:  cipher,
		DataKey: dataKey,
	}); err != nil {
		return "", fmt.Errorf("failed to encrypt tree: %w", err)
	}

	// Marshal encrypted data to YAML using SOPS store
	yamlStore := yaml.Store{}
	encryptedYAML, err := yamlStore.EmitEncryptedFile(tree)
	if err != nil {
		return "", fmt.Errorf("failed to marshal encrypted data: %w", err)
	}

	// For inline storage, we use a compact format
	// Format: ENC[SOPS,<base64-encoded-encrypted-yaml>]
	return fmt.Sprintf("ENC[SOPS,%s]", string(encryptedYAML)), nil
}

// Decrypt decrypts SOPS-encrypted data
func (m *Manager) Decrypt(ciphertext string) (string, error) {
	if ciphertext == "" {
		return "", nil
	}

	// Check if data is SOPS encrypted
	if !strings.HasPrefix(ciphertext, "ENC[SOPS,") {
		return ciphertext, nil // Not encrypted, return as-is
	}

	// Extract encrypted YAML from compact format
	payload := strings.TrimPrefix(ciphertext, "ENC[SOPS,")
	payload = strings.TrimSuffix(payload, "]")

	// Create SOPS tree from encrypted YAML using YAML store
	yamlStore := yaml.Store{}
	tree, err := yamlStore.LoadEncryptedFile([]byte(payload))
	if err != nil {
		return "", fmt.Errorf("failed to unmarshal encrypted data: %w", err)
	}

	// Decrypt using SOPS
	cipher := aes.NewCipher()
	if _, err = common.DecryptTree(common.DecryptTreeOpts{
		Tree:   &tree,
		Cipher: cipher,
		KeyServices: []keyservice.KeyServiceClient{
			keyservice.NewLocalClient(),
		},
		IgnoreMac: false,
	}); err != nil {
		return "", fmt.Errorf("failed to decrypt tree: %w", err)
	}

	// Extract decrypted value
	if len(tree.Branches) == 0 {
		return "", fmt.Errorf("no branches in decrypted tree")
	}

	// Find the "value" key
	for _, item := range tree.Branches[0] {
		if item.Key == "value" {
			return fmt.Sprintf("%v", item.Value), nil
		}
	}

	return "", fmt.Errorf("value not found in decrypted data")
}

// EncryptMap encrypts all values in a map using SOPS
func (m *Manager) EncryptMap(data map[string]string) (map[string]interface{}, error) {
	result := make(map[string]interface{})

	for key, value := range data {
		encrypted, err := m.Encrypt(value)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt key %s: %w", key, err)
		}
		result[key] = encrypted
	}

	return result, nil
}

// DecryptMap decrypts all values in a map using SOPS.
//
// It supports two storage formats:
//
//   - New format (set by ProcessSecretResource): each field value is a compact
//     ENC[AES256_GCM,...] string and the SOPS key-wrapping metadata lives in
//     data["__sops__"]. The full SOPS document is reconstructed in memory and
//     decrypted in one pass using decrypt.Data.
//
//   - Legacy format: each field value is ENC[SOPS,<full-sops-yaml>] produced
//     by the standalone Encrypt() method, decrypted per-value.
func (m *Manager) DecryptMap(data map[string]interface{}) (map[string]string, error) {
	// New format: presence of __sops__ key signals a single shared SOPS tree.
	if sopsBlock, ok := data["__sops__"]; ok {
		return m.decryptSopsDataMap(data, sopsBlock)
	}

	// Legacy per-value format.
	result := make(map[string]string)
	for key, value := range data {
		strValue, ok := value.(string)
		if !ok {
			result[key] = fmt.Sprintf("%v", value)
			continue
		}
		decrypted, err := m.Decrypt(strValue)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt key %s: %w", key, err)
		}
		result[key] = decrypted
	}
	return result, nil
}

// decryptSopsDataMap reconstructs the full SOPS YAML document from the
// per-field ENC[AES256_GCM,...] ciphertexts and the shared __sops__ metadata
// block, then decrypts it in one pass.
func (m *Manager) decryptSopsDataMap(data map[string]interface{}, sopsBlock interface{}) (map[string]string, error) {
	// Reconstruct: {field: ENC[AES256_GCM,...], ..., sops: {metadata}}
	doc := make(map[string]interface{}, len(data))
	for k, v := range data {
		if k == "__sops__" {
			continue
		}
		doc[k] = v
	}
	doc["sops"] = sopsBlock

	yamlBytes, err := goyaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal sops document for decryption: %w", err)
	}

	decryptedBytes, err := decrypt.Data(yamlBytes, "yaml")
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt sops document: %w", err)
	}

	var plain map[string]string
	if err := goyaml.Unmarshal(decryptedBytes, &plain); err != nil {
		return nil, fmt.Errorf("failed to parse decrypted data: %w", err)
	}
	return plain, nil
}

// ProcessSecretResource processes a Secret resource using SOPS.
// It encrypts the entire stringData map as a single SOPS document so that
// each field produces a compact ENC[AES256_GCM,...] value and the SOPS
// key-wrapping metadata (age recipient, encrypted DEK, mac) appears only once
// in a top-level "sops" entry rather than being duplicated per field.
func (m *Manager) ProcessSecretResource(resource map[string]interface{}) error {
	stringData, hasStringData := resource["stringData"].(map[string]interface{})
	if !hasStringData || len(stringData) == 0 {
		return nil
	}

	// Build a plain map of only string values to encrypt.
	plainMap := make(map[string]string, len(stringData))
	for k, v := range stringData {
		if s, ok := v.(string); ok {
			plainMap[k] = s
		}
	}
	if len(plainMap) == 0 {
		delete(resource, "stringData")
		return nil
	}

	// Marshal the plain map to YAML and encrypt it as one SOPS tree.
	yamlData, err := goyaml.Marshal(plainMap)
	if err != nil {
		return fmt.Errorf("failed to marshal stringData: %w", err)
	}

	store := yaml.Store{}
	branches, err := store.LoadPlainFile(yamlData)
	if err != nil {
		return fmt.Errorf("failed to load stringData into SOPS tree: %w", err)
	}

	tree := sops.Tree{Branches: branches}

	var keyGroup sops.KeyGroup
	for _, recipient := range m.recipients {
		key := sopsage.MasterKey{Recipient: fmt.Sprintf("%s", recipient)}
		keyGroup = append(keyGroup, &key)
	}
	tree.Metadata.KeyGroups = []sops.KeyGroup{keyGroup}

	dataKey, errs := tree.GenerateDataKeyWithKeyServices([]keyservice.KeyServiceClient{
		keyservice.NewLocalClient(),
	})
	if len(errs) > 0 {
		return fmt.Errorf("failed to generate data key: %v", errs[0])
	}

	cipher := aes.NewCipher()
	if err := common.EncryptTree(common.EncryptTreeOpts{
		Tree:    &tree,
		Cipher:  cipher,
		DataKey: dataKey,
	}); err != nil {
		return fmt.Errorf("failed to encrypt stringData tree: %w", err)
	}

	// Emit as a SOPS YAML document and parse back to extract per-field
	// ENC[AES256_GCM,...] values plus the sops metadata block.
	encryptedYAML, err := store.EmitEncryptedFile(tree)
	if err != nil {
		return fmt.Errorf("failed to emit encrypted stringData: %w", err)
	}

	var encryptedMap map[string]interface{}
	if err := goyaml.Unmarshal(encryptedYAML, &encryptedMap); err != nil {
		return fmt.Errorf("failed to unmarshal encrypted stringData: %w", err)
	}

	// Get or create data field and copy per-field encrypted values.
	var data map[string]interface{}
	if existingData, ok := resource["data"].(map[string]interface{}); ok {
		data = existingData
	} else {
		data = make(map[string]interface{})
		resource["data"] = data
	}
	for k := range plainMap {
		if v, ok := encryptedMap[k]; ok {
			data[k] = v
		}
	}

	// Store the SOPS key-wrapping metadata in data["__sops__"] so that
	// DecryptMap can reconstruct the full SOPS tree when decryption is
	// requested. This key must be stripped before returning to callers.
	if sopsBlock, ok := encryptedMap["sops"]; ok {
		data["__sops__"] = sopsBlock
	}

	delete(resource, "stringData")
	return nil
}

// EncryptResourceFile encrypts a complete Secret resource file using SOPS
// This is the recommended way for GitOps workflows
func (m *Manager) EncryptResourceFile(yamlContent []byte) ([]byte, error) {
	// Parse YAML to ensure it's valid
	var resource map[string]interface{}
	if err := goyaml.Unmarshal(yamlContent, &resource); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", err)
	}

	// Check if it's a Secret resource
	kind, ok := resource["kind"].(string)
	if !ok || kind != "Secret" {
		return yamlContent, nil // Not a secret, return as-is
	}

	// Create SOPS tree using YAML store
	yamlStore := yaml.Store{}
	branches, err := yamlStore.LoadPlainFile(yamlContent)
	if err != nil {
		return nil, fmt.Errorf("failed to load YAML into SOPS tree: %w", err)
	}

	tree := sops.Tree{
		Branches: branches,
	}

	// Create Age master keys
	var ageKeys []sopsage.MasterKey
	for _, recipient := range m.recipients {
		ageKeys = append(ageKeys, sopsage.MasterKey{
			Recipient: fmt.Sprintf("%s", recipient),
		})
	}

	// Set up key groups
	var keyGroup sops.KeyGroup
	for _, key := range ageKeys {
		keyGroup = append(keyGroup, &key)
	}
	tree.Metadata.KeyGroups = []sops.KeyGroup{keyGroup}
	tree.Metadata.EncryptedRegex = "^(data|stringData)$"

	// Generate data key
	dataKey, errs := tree.GenerateDataKeyWithKeyServices([]keyservice.KeyServiceClient{
		keyservice.NewLocalClient(),
	})
	if len(errs) > 0 {
		return nil, fmt.Errorf("failed to generate data key: %v", errs[0])
	}

	// Encrypt the tree
	cipher := aes.NewCipher()
	if err = common.EncryptTree(common.EncryptTreeOpts{
		Tree:    &tree,
		Cipher:  cipher,
		DataKey: dataKey,
	}); err != nil {
		return nil, fmt.Errorf("failed to encrypt tree: %w", err)
	}

	// Marshal to YAML with SOPS metadata using YAML store
	output, err := yamlStore.EmitEncryptedFile(tree)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal encrypted tree: %w", err)
	}

	return output, nil
}

// DecryptResourceFile decrypts a SOPS-encrypted Secret resource file
// This is used by Git Syncer to decrypt resources before storing in database
func (m *Manager) DecryptResourceFile(yamlContent []byte) ([]byte, error) {
	// Check if content contains SOPS metadata
	if !strings.Contains(string(yamlContent), "sops:") {
		return yamlContent, nil // Not SOPS encrypted
	}

	// Use SOPS decrypt.Data to decrypt the entire file
	decrypted, err := decrypt.Data(yamlContent, "yaml")
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt SOPS file: %w", err)
	}

	return decrypted, nil
}

// GenerateAgeKey generates a new Age key pair
// Returns (privateKey, publicKey, error)
func GenerateAgeKey() (string, string, error) {
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		return "", "", fmt.Errorf("failed to generate Age key: %w", err)
	}

	privateKey := identity.String()
	publicKey := identity.Recipient().String()

	return privateKey, publicKey, nil
}

// SaveAgeKey saves Age private key to file
func SaveAgeKey(privateKey, filePath string) error {
	// Create directory if not exists
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Write key file with secure permissions
	if err := os.WriteFile(filePath, []byte(privateKey+"\n"), 0600); err != nil {
		return fmt.Errorf("failed to write key file: %w", err)
	}

	return nil
}

// GenerateRandomPassword generates a random password
func GenerateRandomPassword(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
	b := make([]byte, length)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}

	return string(b), nil
}

// NoOpManager is a simple implementation for testing without SOPS
type NoOpManager struct{}

func NewNoOpManager() *NoOpManager {
	return &NoOpManager{}
}

func (m *NoOpManager) Encrypt(plaintext string) (string, error) {
	return "ENC[NOOP," + plaintext + "]", nil
}

func (m *NoOpManager) Decrypt(ciphertext string) (string, error) {
	if !strings.HasPrefix(ciphertext, "ENC[NOOP,") {
		return ciphertext, nil
	}
	payload := strings.TrimPrefix(ciphertext, "ENC[NOOP,")
	payload = strings.TrimSuffix(payload, "]")
	return payload, nil
}

func (m *NoOpManager) EncryptMap(data map[string]string) (map[string]interface{}, error) {
	result := make(map[string]interface{})
	for k, v := range data {
		encrypted, _ := m.Encrypt(v)
		result[k] = encrypted
	}
	return result, nil
}

func (m *NoOpManager) DecryptMap(data map[string]interface{}) (map[string]string, error) {
	result := make(map[string]string)
	for k, v := range data {
		if str, ok := v.(string); ok {
			decrypted, _ := m.Decrypt(str)
			result[k] = decrypted
		} else {
			result[k] = fmt.Sprintf("%v", v)
		}
	}
	return result, nil
}

func (m *NoOpManager) ProcessSecretResource(resource map[string]interface{}) error {
	stringData, hasStringData := resource["stringData"].(map[string]interface{})
	if !hasStringData {
		return nil
	}

	var data map[string]interface{}
	if existingData, ok := resource["data"].(map[string]interface{}); ok {
		data = existingData
	} else {
		data = make(map[string]interface{})
		resource["data"] = data
	}

	for key, value := range stringData {
		if strValue, ok := value.(string); ok {
			encrypted, _ := m.Encrypt(strValue)
			data[key] = encrypted
		}
	}

	delete(resource, "stringData")
	return nil
}

func (m *NoOpManager) EncryptResourceFile(yamlContent []byte) ([]byte, error) {
	return yamlContent, nil
}

func (m *NoOpManager) DecryptResourceFile(yamlContent []byte) ([]byte, error) {
	return yamlContent, nil
}
