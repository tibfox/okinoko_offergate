#!/usr/bin/env bash
# Build the contract wasm with the TinyGo version the Magi contracts use.
# Output: artifacts/main.wasm (deploy) and test/artifacts/main.wasm (tests).
set -e
cd "$(dirname "$0")"
mkdir -p artifacts test/artifacts
docker run --rm --cpus=3 -u 0 -v "$PWD":/src -v magi-tinygo-gocache:/root/go -w /src -e GOFLAGS=-buildvcs=false \
  tinygo/tinygo:0.39.0 \
  tinygo build -gc=custom -scheduler=none -panic=trap -no-debug -target=wasm-unknown -o artifacts/main.wasm ./contract
cp artifacts/main.wasm test/artifacts/main.wasm
ls -la artifacts/main.wasm
sha256sum artifacts/main.wasm
