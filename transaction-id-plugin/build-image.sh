#!/bin/bash

# Higress WASM Plugin Docker Image Build Script
# Usage: ./build-image.sh [registry] [name] [tag]

set -e

# Default values
DEFAULT_REGISTRY="${REGISTRY:-docker.io}"
DEFAULT_IMAGE_NAME="transaction-id-plugin"
DEFAULT_IMAGE_TAG="1.0.0"

# Parse arguments or use environment variables
REGISTRY="${1:-$DEFAULT_REGISTRY}"
IMAGE_NAME="${2:-$DEFAULT_IMAGE_NAME}"
IMAGE_TAG="${3:-$DEFAULT_IMAGE_TAG}"

# Full image path
if [ "$REGISTRY" = "docker.io" ]; then
    FULL_IMAGE="${IMAGE_NAME}:${IMAGE_TAG}"
else
    FULL_IMAGE="${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}"
fi

echo "==================================="
echo "Building Higress WASM Plugin Image"
echo "==================================="
echo ""
echo "Registry: ${REGISTRY}"
echo "Image:    ${IMAGE_NAME}"
echo "Tag:      ${IMAGE_TAG}"
echo "Full:     ${FULL_IMAGE}"
echo ""

# Check if main.wasm exists
if [ ! -f "main.wasm" ]; then
    echo "❌ Error: main.wasm not found!"
    echo ""
    echo "Please build the WASM file first:"
    echo "  go mod tidy"
    echo "  GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o main.wasm ./"
    echo ""
    exit 1
fi

echo "✅ Found main.wasm ($(stat -f%z main.wasm 2>/dev/null || stat -c%s main.wasm 2>/dev/null || echo "unknown") bytes)"
echo ""

# Build Docker image
echo "🔨 Building Docker image..."
docker build -t ${FULL_IMAGE} -f Dockerfile .

if [ $? -eq 0 ]; then
    echo ""
    echo "✅ Build successful!"
    echo ""
    echo "Next steps:"
    echo ""
    echo "1. Push to registry:"
    echo "   docker push ${FULL_IMAGE}"
    echo ""
    echo "2. Use in Higress Console:"
    echo "   oci://${FULL_IMAGE}"
    echo ""
    echo "3. Or apply via CRD:"
    echo "   kubectl apply -f wasm-plugin.yaml"
    echo ""
else
    echo ""
    echo "❌ Build failed!"
    exit 1
fi
