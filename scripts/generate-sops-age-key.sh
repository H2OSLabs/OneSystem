#!/bin/bash

# Generate Age key for SOPS encryption
# This script helps generate Age keys compatible with SOPS

set -e

echo "=== OneSystem SOPS Age Key Generator ===="
echo

# Check if age-keygen is installed
if ! command -v age-keygen &> /dev/null; then
    echo "Error: age-keygen not found!"
    echo
    echo "Please install age first:"
    echo "  - macOS: brew install age"
    echo "  - Linux: apt-get install age (or download from https://github.com/FiloSottile/age)"
    echo "  - Windows: Download from https://github.com/FiloSottile/age/releases"
    exit 1
fi

# Create .one directory if it doesn't exist
mkdir -p ~/.one/sops

# Generate key
echo "Generating Age key pair for SOPS..."
KEY_FILE=~/.one/sops/age-key.txt
age-keygen -o "$KEY_FILE"

echo
echo "✓ Key generated successfully!"
echo
echo "=================================================="
echo "Key file: $KEY_FILE"
echo
cat "$KEY_FILE"
echo "=================================================="
echo

# Extract public key
PUBLIC_KEY=$(grep "# public key:" "$KEY_FILE" | cut -d: -f2 | tr -d ' ')

echo "To use this key with SOPS:"
echo
echo "1. Set environment variable:"
echo "   export SOPS_AGE_KEY_FILE=$KEY_FILE"
echo "   # OR"
echo "   export SOPS_AGE_KEY=\$(cat $KEY_FILE | grep AGE-SECRET-KEY)"
echo
echo "2. Update .sops.yaml with your public key:"
echo "   age: $PUBLIC_KEY"
echo
echo "3. Or use environment variable:"
echo "   export SOPS_AGE_RECIPIENTS=$PUBLIC_KEY"
echo
echo "⚠️  IMPORTANT Security Notes:"
echo "   - Keep the private key ($KEY_FILE) secure!"
echo "   - Do NOT commit it to git"
echo "   - Add ~/.one/sops/ to .gitignore"
echo "   - In production, use cloud KMS (AWS KMS, GCP KMS, Azure Key Vault)"
echo
echo "Test encryption with:"
echo "  sops -e -i examples/secret-sample.yaml"
echo
echo "Test decryption with:"
echo "  sops -d examples/secret-sample.yaml"
echo
