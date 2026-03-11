# Local Testing Setup

This directory contains the local testing environment for the transaction-id-plugin.

## Files

- `docker-compose.yaml` - Docker Compose configuration for local testing
- `envoy.yaml` - Envoy proxy configuration with WASM plugin loaded
- `test-local.sh` - Test script to verify the plugin

## Quick Start

```bash
# Start the test environment
docker compose up -d

# Run tests
./test-local.sh

# View logs
docker compose logs -f envoy

# Stop the environment
docker compose down
```

## Testing Manually

### Test 1: Request without x-transaction-id (should add one)
```bash
curl -v http://127.0.0.1:10000/get
```

Expected: Response should include `x-transaction-id` header with a UUID v4 value.

### Test 2: Request with existing x-transaction-id (should preserve it)
```bash
curl -v -H "x-transaction-id: existing-id-123" http://127.0.0.1:10000/get
```

Expected: Response should preserve the existing `x-transaction-id: existing-id-123` header.

### Test 3: Baseline (without plugin)
```bash
curl -v http://127.0.0.1:12345/get
```

This bypasses the gateway and directly calls httpbin for comparison.
