# Test image: Go + WasmEdge 0.13.4 (the runtime the Magi node and its
# contract test utils link against). Mirrors go-vsc-node's Dockerfile.
FROM golang:1.25.7-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends git python3 curl ca-certificates && rm -rf /var/lib/apt/lists/*
RUN curl -sSfL https://raw.githubusercontent.com/WasmEdge/WasmEdge/0.13.4/utils/install.sh -o /tmp/wasmedge-install.sh && \
    echo "89460d9ea15f097e2831c099ee8adb6975b9ffff8a919b33874a655cd54420c0  /tmp/wasmedge-install.sh" | sha256sum -c - && \
    bash /tmp/wasmedge-install.sh -v 0.13.4 -p /usr/local && \
    rm -f /tmp/wasmedge-install.sh
ENV CGO_ENABLED=1
WORKDIR /src
