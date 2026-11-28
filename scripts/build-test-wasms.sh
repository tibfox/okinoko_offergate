#!/usr/bin/env bash
# Build the extra wasm files the tests embed:
#   test/artifacts/old.wasm    this contract at OLD_COMMIT (the code live on
#                              mainnet before custom tokens), for the upgrade test
#   test/artifacts/token.wasm  the 3Speak Points (3SP) token at TOKEN_COMMIT
set -e
cd "$(dirname "$0")/.."
OLD_COMMIT="${OLD_COMMIT:-594ab5a}"
TOKEN_REPO="${TOKEN_REPO:-https://github.com/Mantequilla-Soft/3speak-points-contract.git}"
TOKEN_COMMIT="${TOKEN_COMMIT:-0686ace}"
F="-gc=custom -scheduler=none -panic=trap -no-debug -target=wasm-unknown"
mkdir -p .cache test/artifacts

rm -rf .cache/old-src && mkdir -p .cache/old-src
git archive "$OLD_COMMIT" | tar -x -C .cache/old-src
docker run --rm --cpus=3 -u 0 -v "$PWD/.cache/old-src":/src -v "$PWD/test/artifacts":/out -v magi-tinygo-gocache:/root/go -w /src \
  -e GOFLAGS=-buildvcs=false tinygo/tinygo:0.39.0 tinygo build $F -o /out/old.wasm ./contract
echo "$OLD_COMMIT" > test/artifacts/old.commit

if [ ! -d .cache/token-src/.git ]; then
  git clone -q "$TOKEN_REPO" .cache/token-src
fi
git -C .cache/token-src fetch -q origin
git -C .cache/token-src checkout -q "$TOKEN_COMMIT"
docker run --rm --cpus=3 -u 0 -v "$PWD/.cache/token-src":/src -v "$PWD/test/artifacts":/out -v magi-tinygo-gocache:/root/go -w /src \
  -e GOFLAGS=-buildvcs=false tinygo/tinygo:0.39.0 tinygo build $F -o /out/token.wasm ./contract
echo "$TOKEN_COMMIT" > test/artifacts/token.commit
ls -la test/artifacts/old.wasm test/artifacts/token.wasm
