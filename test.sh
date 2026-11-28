#!/usr/bin/env bash
# Build the wasm files, then run the Go tests inside the WasmEdge test image
# (Go + WasmEdge 0.13.4, the runtime the Magi node and its test utils use).
# Usage: ./test.sh [go test flags]   e.g. ./test.sh -count=1 -run Token
# Packages: PKGS (default ./test/...)
set -e
cd "$(dirname "$0")"
./build.sh
{ [ -f test/artifacts/old.wasm ] && [ -f test/artifacts/token.wasm ]; } || ./scripts/build-test-wasms.sh
docker build -q -t magi-contract-test -f docker/test.Dockerfile docker >/dev/null
PKGS="${PKGS:-./test/...}"
docker run --rm --cpus=3 -v "$PWD":/src -v magi-test-gocache:/go/pkg/mod -v magi-test-buildcache:/root/.cache/go-build -w /src \
  magi-contract-test go test -p 3 "$@" $PKGS
