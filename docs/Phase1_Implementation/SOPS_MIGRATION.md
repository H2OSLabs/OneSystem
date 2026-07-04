# OneSystem - SOPS Migration Guide

**Date**: 2026-01-06
**Migration**: Age → SOPS
**Reason**: GitOps Compatibility

---

## 📋 Migration Overview

OneSystem has migrated from Age-based inline encryption to SOPS (Secrets OPerationS) for better GitOps compatibility.

### Why SOPS?

| Feature | Age (Previous) | SOPS (Current) |
|---------|---------------|----------------|
| **GitOps Support** | ❌ Manual only | ✅ Native support |
| **File Encryption** | ❌ Inline only | ✅ YAML/JSON files |
| **Key Management** | Manual | KMS / Vault / Age |
| **Partial Encryption** | ❌ | ✅ Only sensitive fields |
| **Version Control** | ❌ | ✅ Git-friendly format |
| **Multi-Cloud** | ❌ | ✅ AWS/GCP/Azure KMS |
| **Industry Standard** | ❌ | ✅ Used by Kubernetes ecosystem |

---

## 🔄 What Changed

### 1. Secret Manager API

**Before (Age):**
```go
manager, err := secret.NewManager(publicKey, privateKey)
```

**After (SOPS):**
```go
manager, err := secret.NewManager()  // No keys needed!
// Configuration via environment variables
```

### 2. Environment Variables

**Before:**
```bash
AGE_PUBLIC_KEY=age1xxxxx
AGE_PRIVATE_KEY=AGE-SECRET-KEY-1xxxxx
```

**After:**
```bash
# Option 1: Age backend (simple)
SOPS_AGE_KEY_FILE=~/.one/sops/age-key.txt

# Option 2: AWS KMS (production)
AWS_ACCESS_KEY_ID=xxxxx
AWS_SECRET_ACCESS_KEY=xxxxx

# Option 3: GCP KMS
GOOGLE_APPLICATION_CREDENTIALS=/path/to/service-account.json

# Option 4: Azure Key Vault
AZURE_TENANT_ID=xxxxx
AZURE_CLIENT_ID=xxxxx
AZURE_CLIENT_SECRET=xxxxx
```

### 3. Encryption Format

**Before (Age):**
```
ENC[AGE,age1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx]
```

**After (SOPS):**
```yaml
password: ENC[AES256_GCM,data:c2VjcmV0,iv:xxx,tag:yyy,type:str]
sops:
  age:
    - recipient: age1xxxxx
      enc: |
        -----BEGIN AGE ENCRYPTED FILE-----
        ...
        -----END AGE ENCRYPTED FILE-----
  version: 3.11.0
```

### 4. Secret Resource Format

**Before:**
```yaml
apiVersion: v1
kind: Secret
metadata:
  name: db-creds
data:
  password: ENC[AGE,age1xxxxx]  # Inline encryption
```

**After (SOPS-encrypted file):**
```yaml
apiVersion: v1
kind: Secret
metadata:
  name: db-creds
stringData:
  username: ENC[AES256_GCM,data:YWRtaW4=,iv:xxx,tag:yyy,type:str]
  password: ENC[AES256_GCM,data:c2VjcmV0,iv:xxx,tag:yyy,type:str]
sops:
  age:
    - recipient: age1xxxxx
  version: 3.11.0
```

---

## 🚀 Migration Steps

### Step 1: Install SOPS CLI (Optional but Recommended)

```bash
# macOS
brew install sops

# Linux
wget https://github.com/getsops/sops/releases/download/v3.11.0/sops-v3.11.0.linux.amd64
chmod +x sops-v3.11.0.linux.amd64
sudo mv sops-v3.11.0.linux.amd64 /usr/local/bin/sops

# Windows
# Download from https://github.com/getsops/sops/releases
```

### Step 2: Generate Age Key for SOPS

```bash
# Use OneSystem's helper script
bash scripts/generate-sops-age-key.sh

# Or manually
age-keygen -o ~/.one/sops/age-key.txt
```

### Step 3: Configure SOPS

**Set environment variable:**
```bash
export SOPS_AGE_KEY_FILE=~/.one/sops/age-key.txt
```

**Or add to `.env`:**
```bash
SOPS_AGE_KEY_FILE=~/.one/sops/age-key.txt
```

### Step 4: Update `.sops.yaml`

```yaml
creation_rules:
  - path_regex: \.ya?ml$
    encrypted_regex: ^(data|stringData)$
    age: age1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

Replace `age1xxxxx` with your public key from Step 2.

### Step 5: Test Encryption

Create a test secret file:
```yaml
# test-secret.yaml
apiVersion: v1
kind: Secret
metadata:
  name: test
stringData:
  password: my-secret-password
```

Encrypt it:
```bash
sops -e -i test-secret.yaml
```

Decrypt it (view):
```bash
sops -d test-secret.yaml
```

### Step 6: Update Existing Secrets

If you have existing secrets with Age encryption:

1. Decrypt with old Age manager
2. Re-encrypt with SOPS
3. Commit to Git repository

---

## 🎯 Usage Examples

### Encrypting a Secret File

```bash
# Encrypt in-place
sops -e -i examples/secret-sops-sample.yaml

# View encrypted file
cat examples/secret-sops-sample.yaml

# Decrypt and view
sops -d examples/secret-sops-sample.yaml
```

### Editing Encrypted Files

```bash
# SOPS provides an edit mode that decrypts, lets you edit, then re-encrypts
sops examples/secret-sops-sample.yaml
```

### Using with OneSystem API

```bash
# The API automatically detects and decrypts SOPS-encrypted resources
curl -X POST http://localhost:8080/api/v1/Secret \
  -H "Content-Type: application/yaml" \
  --data-binary @examples/secret-sops-sample.yaml
```

### Using with CLI

```bash
# Apply SOPS-encrypted secret
./bin/one apply -f examples/secret-sops-sample.yaml
```

---

## 🏗️ GitOps Integration

### How it Works

```
┌─────────────────┐
│  Git Repository │  ← SOPS-encrypted YAML files
│  (secrets/*.yaml)│
└────────┬────────┘
         │
         │ Git Syncer pulls files
         ▼
┌─────────────────┐
│  Git Syncer     │
│  (Future Phase) │
│  - Detects SOPS │  ← Uses SOPS_AGE_KEY_FILE
│  - Decrypts     │
│  - Syncs to DB  │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  PostgreSQL     │  ← Decrypted data (or re-encrypted)
│  (JSONB)        │
└─────────────────┘
```

### Example Git Repository Structure

```
git-repo/
├── .sops.yaml                    # SOPS configuration
├── resources/
│   ├── ecs/
│   │   └── web-server.yaml       # Not encrypted (no secrets)
│   └── secrets/
│       ├── db-credentials.yaml   # SOPS encrypted
│       └── api-keys.yaml         # SOPS encrypted
```

### Git Workflow

```bash
# 1. Clone repository
git clone https://github.com/org/onesystem-resources.git
cd onesystem-resources

# 2. Edit secret (SOPS handles decryption automatically)
sops resources/secrets/db-credentials.yaml

# 3. Commit (encrypted file is committed)
git add resources/secrets/db-credentials.yaml
git commit -m "Update database password"
git push

# 4. Git Syncer detects changes and syncs to OneSystem
# (Automatic in future phase)
```

---

## 🔐 Security Best Practices

### 1. Key Management

**Development:**
- ✅ Use Age with SOPS_AGE_KEY_FILE
- ✅ Store private key in `~/.one/sops/age-key.txt`
- ❌ Never commit private key to Git

**Production:**
- ✅ Use Cloud KMS (AWS KMS, GCP KMS, Azure Key Vault)
- ✅ Rotate keys regularly
- ✅ Use different keys per environment
- ✅ Implement key access audit logs

### 2. File Permissions

```bash
# Protect private key
chmod 600 ~/.one/sops/age-key.txt

# Protect SOPS config
chmod 644 .sops.yaml  # Public key is safe to commit
```

### 3. Git Configuration

Add to `.gitignore`:
```
# Never commit private keys
.one/sops/*.txt
*.age
*-key.txt

# SOPS config with environment-specific keys
.sops.local.yaml
```

### 4. Environment Separation

Use different keys for different environments:

```yaml
# .sops.yaml
creation_rules:
  - path_regex: secrets/production/.*\.yaml$
    kms:
      - arn: arn:aws:kms:us-east-1:123456789012:key/prod-key

  - path_regex: secrets/staging/.*\.yaml$
    age: age1staging...

  - path_regex: secrets/dev/.*\.yaml$
    age: age1dev...
```

---

## 🔧 Troubleshooting

### Error: "no decryption key found"

**Problem**: SOPS can't find decryption key

**Solution**:
```bash
# Verify key is set
echo $SOPS_AGE_KEY_FILE
echo $SOPS_AGE_KEY

# Check key file exists
ls -la ~/.one/sops/age-key.txt

# Check key file permissions
chmod 600 ~/.one/sops/age-key.txt
```

### Error: "failed to decrypt with SOPS"

**Problem**: File was encrypted with different key

**Solution**:
```bash
# Check which key was used to encrypt
sops -d --extract '["sops"]["age"]' encrypted-file.yaml

# Re-encrypt with correct key
sops updatekeys encrypted-file.yaml
```

### NoOp Manager is Being Used

**Problem**: OneSystem falls back to NoOpManager

**Cause**: No SOPS configuration found

**Solution**:
```bash
# Set SOPS_AGE_KEY_FILE
export SOPS_AGE_KEY_FILE=~/.one/sops/age-key.txt

# Or SOPS_AGE_KEY directly
export SOPS_AGE_KEY=$(cat ~/.one/sops/age-key.txt | grep AGE-SECRET-KEY)

# Restart API server
./bin/api-server
```

---

## 📊 Comparison Matrix

| Feature | Age (Old) | SOPS (New) |
|---------|-----------|------------|
| **Setup Complexity** | Simple | Moderate |
| **GitOps Ready** | ❌ | ✅ |
| **File Encryption** | ❌ | ✅ |
| **Inline Encryption** | ✅ | ⚠️  Limited |
| **Key Rotation** | Manual | Built-in |
| **Multi-Backend** | ❌ | ✅ |
| **Partial Encryption** | ❌ | ✅ |
| **Audit Support** | ❌ | ✅ (with KMS) |
| **Team Sharing** | Hard | Easy (KMS) |

---

## 🎓 Learning Resources

- **SOPS GitHub**: https://github.com/getsops/sops
- **SOPS with Age**: https://github.com/getsops/sops#age
- **Age Encryption**: https://age-encryption.org/
- **AWS KMS**: https://docs.aws.amazon.com/kms/
- **GCP KMS**: https://cloud.google.com/kms/docs
- **Azure Key Vault**: https://learn.microsoft.com/en-us/azure/key-vault/

---

## ❓ FAQ

### Q: Do I need to install SOPS CLI?
**A**: Not required for API usage, but recommended for:
- Encrypting files before committing to Git
- Editing encrypted files
- Manual operations

### Q: Can I still use Age?
**A**: Yes! SOPS supports Age as a backend. You can use SOPS with Age keys.

### Q: What about existing Age-encrypted data?
**A**: The old Age implementation is backed up in `pkg/secret/manager_age_backup.go`. You can decrypt old data and re-encrypt with SOPS.

### Q: How does this affect the API?
**A**: API interface remains the same. SOPS encryption happens transparently.

### Q: What's the migration path?
**A**:
1. Phase 1 (Current): API with SOPS support
2. Phase 2: Git Syncer with SOPS decryption
3. Phase 3: Full GitOps workflow

---

## 🚦 Next Steps

After completing this migration:

1. ✅ Update documentation
2. ✅ Update example files
3. ✅ Test with real secrets
4. ⏭️ Implement Git Syncer (Phase 2)
5. ⏭️ Implement full GitOps workflow

---

**Migration Completed**: 2026-01-06
**Maintained By**: OneSystem Development Team
