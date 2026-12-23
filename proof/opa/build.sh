#!/usr/bin/env bash
# Builds OPA v1.23.3 as its release does: Go 1.27.5, CGO off, -buildmode=exe, the tag opa_wasm. The release also writes the name of its build host, which changes nothing here.
# Usage: build.sh <output> [toolchain]
set -euo pipefail
out=$(realpath -m "$1"); toolchain=${2:-go1.27.5}
work=$(mktemp -d); trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
export GOMODCACHE=$work/mod GOPATH=$work/path GOCACHE=$work/cache GOTOOLCHAIN=$toolchain GOFLAGS=-buildmode=exe CGO_ENABLED=0
export GOSUMDB=sum.golang.org GOPRIVATE='github.com/page-fault-in-nonpaged-area/*' GOOS=linux GOARCH=amd64
cd "$work"
go mod download github.com/open-policy-agent/opa@v1.23.3
cp -r "$GOMODCACHE/github.com/open-policy-agent/opa@v1.23.3" src
chmod -R u+w src
cd src
go build -tags=opa_wasm -o "$out" .
go version "$out"; sha256sum "$out"
