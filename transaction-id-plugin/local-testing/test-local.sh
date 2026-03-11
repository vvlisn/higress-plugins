#!/bin/bash

# Transaction ID Plugin Local Test Script
# This script tests the WASM plugin functionality

set -e

echo "==================================="
echo "Transaction ID Plugin Test Script"
echo "==================================="
echo ""

# Colors for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Check if docker compose is running
if ! docker compose ps | grep -q "envoy"; then
    echo -e "${YELLOW}Starting docker compose...${NC}"
    docker compose up -d
    echo "Waiting for services to start..."
    sleep 5
fi

echo -e "${GREEN}Services are running${NC}"
echo ""

# Test 1: Request without x-transaction-id (should add one)
echo "Test 1: Request without x-transaction-id header"
echo "------------------------------------------------"
echo "Command: curl -s -H 'X-Test: test1' http://127.0.0.1:10000/get"
echo ""

RESPONSE1=$(curl -s -H "X-Test: test1" http://127.0.0.1:10000/get)
echo "Response body:"
echo "$RESPONSE1" | jq '.headers' 2>/dev/null || echo "$RESPONSE1"
echo ""

# Extract transaction-id from response
TRANSACTION_ID1=$(echo "$RESPONSE1" | grep -o '"X-Transaction-Id": "[^"]*"' | cut -d'"' -f4)

if [ -n "$TRANSACTION_ID1" ]; then
    echo -e "${GREEN}✓ PASS: x-transaction-id header added: $TRANSACTION_ID1${NC}"
    
    # Validate UUID v4 format
    if [[ "$TRANSACTION_ID1" =~ ^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$ ]]; then
        echo -e "${GREEN}✓ PASS: Valid UUID v4 format${NC}"
    else
        echo -e "${YELLOW}⚠ WARNING: May not be standard UUID v4 format, but valid ID${NC}"
    fi
else
    echo -e "${RED}✗ FAIL: x-transaction-id header not found${NC}"
fi
echo ""

# Test 2: Request with existing x-transaction-id (should preserve it)
echo "Test 2: Request with existing x-transaction-id header"
echo "------------------------------------------------------"
echo "Command: curl -s -H 'x-transaction-id: existing-id-123' http://127.0.0.1:10000/get"
echo ""

RESPONSE2=$(curl -s -H "x-transaction-id: existing-id-123" http://127.0.0.1:10000/get)
echo "Response body:"
echo "$RESPONSE2" | jq '.headers' 2>/dev/null || echo "$RESPONSE2"
echo ""

# Extract transaction-id from response
TRANSACTION_ID2=$(echo "$RESPONSE2" | grep -o '"X-Transaction-Id": "[^"]*"' | cut -d'"' -f4)

if [ "$TRANSACTION_ID2" = "existing-id-123" ]; then
    echo -e "${GREEN}✓ PASS: Existing x-transaction-id preserved: $TRANSACTION_ID2${NC}"
else
    echo -e "${RED}✗ FAIL: Existing x-transaction-id not preserved${NC}"
    echo "Expected: existing-id-123"
    echo "Got: $TRANSACTION_ID2"
fi
echo ""

# Test 3: Baseline test (without plugin)
echo "Test 3: Baseline (direct httpbin, no plugin)"
echo "---------------------------------------------"
echo "Command: curl -s http://127.0.0.1:12345/get"
echo ""

RESPONSE3=$(curl -s http://127.0.0.1:12345/get)
echo "Response body:"
echo "$RESPONSE3" | jq '.headers' 2>/dev/null || echo "$RESPONSE3"
echo ""

# Extract transaction-id from response
TRANSACTION_ID3=$(echo "$RESPONSE3" | grep -o '"X-Transaction-Id": "[^"]*"' | cut -d'"' -f4)

if [ -z "$TRANSACTION_ID3" ]; then
    echo -e "${GREEN}✓ PASS: No x-transaction-id header (expected for baseline)${NC}"
else
    echo -e "${RED}✗ FAIL: Unexpected x-transaction-id header found${NC}"
fi
echo ""

# Summary
echo "==================================="
echo "Test Summary"
echo "==================================="
echo ""
echo "Test 1 (Add new ID):    $([ -n "$TRANSACTION_ID1" ] && echo -e "${GREEN}PASS${NC}" || echo -e "${RED}FAIL${NC}")"
echo "Test 2 (Preserve ID):   $([ "$TRANSACTION_ID2" = "existing-id-123" ] && echo -e "${GREEN}PASS${NC}" || echo -e "${RED}FAIL${NC}")"
echo "Test 3 (Baseline):      $([ -z "$TRANSACTION_ID3" ] && echo -e "${GREEN}PASS${NC}" || echo -e "${RED}FAIL${NC}")"
echo ""

# View logs
echo "==================================="
echo "Recent Envoy Logs (last 10 lines)"
echo "==================================="
docker compose logs --tail=10 envoy
