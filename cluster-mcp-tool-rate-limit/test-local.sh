#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR=$(dirname "$0")

cd "$SCRIPT_DIR"

echo "[1/5] Run unit tests"
go test ./...

echo "[2/5] Build wasm plugin"
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o main.wasm ./

echo "[3/5] Start local Envoy + Redis"
docker compose up -d

cleanup() {
  echo "[5/5] Stop local stack"
  docker compose down
}
trap cleanup EXIT

echo "[4/5] Send MCP tool requests"
sleep 5

for i in 1 2 3; do
  echo "----- request ${i} -----"
  curl -sS -i http://127.0.0.1:10000/anything/mcp-server \
    -H 'content-type: application/json' \
    -H 'x-obot-user: demo-user' \
    -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather","arguments":{"location":"Hangzhou"}}}'
  echo
  sleep 0.2
done

echo "----- redis keys -----"
docker compose exec redis redis-cli KEYS 'higress-cluster-mcp-tool-rate-limit:*'
