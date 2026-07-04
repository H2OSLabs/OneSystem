#!/bin/bash

# OneSystem Quick Start Script
# This script demonstrates the complete workflow

set -e

echo "=== OneSystem Quick Start ==="
echo

# Colors
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check if binaries exist
if [ ! -f "bin/api-server" ] || [ ! -f "bin/one" ]; then
    echo -e "${YELLOW}Building binaries...${NC}"
    make all
    echo
fi

echo -e "${BLUE}Step 1: Starting PostgreSQL${NC}"
docker-compose up -d postgres
echo -e "${GREEN}✓ PostgreSQL started${NC}"
echo

echo -e "${BLUE}Step 2: Starting API Server (in background)${NC}"
export DB_HOST=localhost
export DB_PORT=5432
export DB_USER=onesystem
export DB_PASSWORD=onesystem_dev_password
export DB_NAME=onesystem
export DB_SSLMODE=disable
export ONEAUTH_BASE_URL=http://localhost:8080

# Start API Server in background
./bin/api-server &
API_PID=$!
echo -e "${GREEN}✓ API Server started (PID: $API_PID)${NC}"
echo

# Wait for API Server to be ready
echo -e "${YELLOW}Waiting for API Server to be ready...${NC}"
sleep 5

# Check health
if curl -s http://localhost:8080/health > /dev/null; then
    echo -e "${GREEN}✓ API Server is healthy${NC}"
else
    echo -e "${YELLOW}Warning: API Server health check failed, continuing anyway...${NC}"
fi
echo

echo -e "${BLUE}Step 3: Using CLI to interact with OneSystem${NC}"
echo

# Login (note: will fail if OneAuth is not running)
echo -e "${YELLOW}3.1 Login to OneSystem${NC}"
echo "Command: ./bin/one login -u admin -p password -s http://localhost:8080"
echo -e "${YELLOW}(Note: This will fail if OneAuth is not running. That's OK for this demo)${NC}"
# ./bin/one login -u admin -p password -s http://localhost:8080 || echo "Login skipped (OneAuth not available)"
echo

# Create resource without auth (since we're using OptionalAuth)
echo -e "${YELLOW}3.2 Create a resource${NC}"
echo "Command: ./bin/one apply -f examples/ecs-sample.json"
./bin/one apply -f examples/ecs-sample.json || echo "Skipped (auth required)"
echo

echo -e "${YELLOW}3.3 List resources${NC}"
echo "Command: ./bin/one get ECS"
./bin/one get ECS || echo "Skipped (auth required)"
echo

echo -e "${YELLOW}3.4 Get specific resource${NC}"
echo "Command: ./bin/one get ECS web-server-01"
./bin/one get ECS web-server-01 || echo "Skipped (auth required)"
echo

echo -e "${YELLOW}3.5 Delete resource${NC}"
echo "Command: ./bin/one delete ECS web-server-01"
./bin/one delete ECS web-server-01 || echo "Skipped (auth required)"
echo

echo -e "${BLUE}Step 4: Direct API Testing${NC}"
echo

echo -e "${YELLOW}4.1 Health check${NC}"
curl -s http://localhost:8080/health | jq . || curl -s http://localhost:8080/health
echo

echo -e "${YELLOW}4.2 Create ECS resource${NC}"
curl -s -X POST http://localhost:8080/api/v1/ECS \
  -H "Content-Type: application/json" \
  -d @examples/ecs-sample.json | jq . || echo "Failed (check if jq is installed)"
echo

echo -e "${YELLOW}4.3 List ECS resources${NC}"
curl -s http://localhost:8080/api/v1/ECS | jq . || curl -s http://localhost:8080/api/v1/ECS
echo

echo -e "${BLUE}Step 5: Cleanup${NC}"
echo "Stopping API Server..."
kill $API_PID || echo "API Server already stopped"
echo

echo -e "${GREEN}=== Quick Start Complete! ===${NC}"
echo
echo "Next steps:"
echo "  1. Start OneAuth: cd ../one-auth && docker-compose up -d"
echo "  2. Run full integration tests: bash scripts/test-api.sh"
echo "  3. Read the docs: docs/Phase1_Implementation/README.md"
echo
