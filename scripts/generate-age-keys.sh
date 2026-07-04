#!/bin/bash

# Generate Age key pair for OneSystem Secret Manager
# This script helps generate Age encryption keys for development/testing

set -e

echo "=== OneSystem Age Key Generator ==="
echo

# Check if age is installed
if ! command -v age-keygen &> /dev/null; then
    echo "Error: age-keygen not found!"
    echo
    echo "Please install age first:"
    echo "  - macOS: brew install age"
    echo "  - Linux: apt-get install age (or download from https://github.com/FiloSottile/age)"
    echo "  - Windows: Download from https://github.com/FiloSottile/age/releases"
    exit 1
fi

# Generate key pair
echo "Generating Age key pair..."
OUTPUT=$(age-keygen 2>&1)

# Extract keys
PUBLIC_KEY=$(echo "$OUTPUT" | grep "public key:" | cut -d: -f2 | tr -d ' ')
PRIVATE_KEY=$(echo "$OUTPUT" | grep "AGE-SECRET-KEY-" | tr -d '#' | tr -d ' ')

echo
echo "✓ Keys generated successfully!"
echo
echo "=================================================="
echo "PUBLIC KEY (for encryption):"
echo "$PUBLIC_KEY"
echo
echo "PRIVATE KEY (keep this SECRET!):"
echo "$PRIVATE_KEY"
echo "=================================================="
echo
echo "Add these to your .env file:"
echo
echo "AGE_PUBLIC_KEY=$PUBLIC_KEY"
echo "AGE_PRIVATE_KEY=$PRIVATE_KEY"
echo
echo "⚠️  IMPORTANT: Keep the private key secure!"
echo "   - Do NOT commit it to git"
echo "   - Store it in a password manager or secrets vault"
echo "   - In production, use proper key management (e.g., HashiCorp Vault)"
echo
