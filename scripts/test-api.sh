#!/bin/bash

# OneSystem API Test Script
# Usage: ./scripts/test-api.sh

set -e

API_BASE="http://localhost:8080/api/v1"

echo "=== OneSystem API Test Script ==="
echo

# Check health
echo "1. Checking API health..."
curl -s "$API_BASE/../health" | jq .
echo

# Create ECS resource
echo "2. Creating ECS resource..."
curl -s -X POST "$API_BASE/ECS" \
  -H "Content-Type: application/json" \
  -d @examples/ecs-sample.json | jq .
echo

# Get ECS resource
echo "3. Getting ECS resource..."
curl -s "$API_BASE/ECS/web-server-01" | jq .
echo

# List all ECS resources
echo "4. Listing all ECS resources..."
curl -s "$API_BASE/ECS?page=1&size=10" | jq .
echo

# Search with OneQL
echo "5. Searching with OneQL (owner:admin)..."
curl -s -X POST "$API_BASE/resources/search" \
  -H "Content-Type: application/json" \
  -d '{
    "kind": "ECS",
    "q": "owner:admin label.env:production",
    "page": 1,
    "size": 20
  }' | jq .
echo

# Create Service resource
echo "6. Creating Service resource..."
curl -s -X POST "$API_BASE/Service" \
  -H "Content-Type: application/json" \
  -d @examples/service-sample.json | jq .
echo

# Update ECS resource
echo "7. Updating ECS resource..."
curl -s -X PUT "$API_BASE/ECS/web-server-01" \
  -H "Content-Type: application/json" \
  -d '{
    "apiVersion": "v1",
    "kind": "ECS",
    "metadata": {
      "name": "web-server-01",
      "owner": "admin",
      "labels": {
        "env": "production",
        "team": "platform",
        "role": "web",
        "updated": "true"
      }
    },
    "spec": {
      "provider": "aws",
      "region": "us-west-2",
      "instance_id": "i-0123456789abcdef0",
      "instance_type": "t3.large",
      "public_ip": "54.123.45.67",
      "private_ip": "10.0.1.100"
    }
  }' | jq .
echo

# Delete Service resource
echo "8. Deleting Service resource..."
curl -s -X DELETE "$API_BASE/Service/user-api" -w "\nHTTP Status: %{http_code}\n"
echo

# Delete ECS resource
echo "9. Deleting ECS resource..."
curl -s -X DELETE "$API_BASE/ECS/web-server-01" -w "\nHTTP Status: %{http_code}\n"
echo

echo "=== Test completed ==="
