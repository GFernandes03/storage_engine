#!/usr/bin/env bash
set -e
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
command -v go >/dev/null || { echo "Go 1.22+ não encontrado (veja o README)" >&2; exit 1; }
export GOCACHE="${GOCACHE:-${TMPDIR:-/tmp}/ed2-go-cache}"
(cd "$DIR" && go build -o "$DIR/engine_bin" ./cmd/engine)
exec "$DIR/engine_bin" "$@"