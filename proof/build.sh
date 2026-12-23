#!/usr/bin/env bash
# Builds the tools, p2p-d, and OPA into <folder>. OPA is built only once. Usage: build.sh <folder>
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); bin=$(realpath -m "$1"); mkdir -p "$bin"
export GOPRIVATE='github.com/page-fault-in-nonpaged-area/*' CGO_ENABLED=0
cd "$here"
go build -o "$bin/" ./cmd/...
cd "$here/../../p2p-d"
go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$bin/p2p-d" ./cmd/p2p-d
[ -x "$bin/opa" ] || TMPDIR=${TMPDIR:-/tmp} "$here/opa/build.sh" "$bin/opa"
