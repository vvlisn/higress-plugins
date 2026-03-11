#!/bin/bash

# Run Unit Tests Script
# This script runs all unit tests for the transaction-id-plugin

set -e

echo "==================================="
echo "Running Transaction ID Plugin Tests"
echo "==================================="
echo ""

# Colors for output
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo "📦 Installing dependencies..."
go mod tidy

echo ""
echo "🧪 Running unit tests..."
echo ""

# Run tests with verbose output
if go test -v; then
    echo ""
    echo -e "${GREEN}✅ All tests passed!${NC}"
    echo ""
    exit 0
else
    echo ""
    echo -e "${RED}❌ Some tests failed!${NC}"
    echo ""
    exit 1
fi
