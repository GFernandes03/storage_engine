#!/usr/bin/env bash
set -e

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [ ! -f "$DIR/engine_bin" ]; then
    (cd "$DIR" && go build -o engine_bin ./cmd/engine)
fi

exec "$DIR/engine_bin" "$@"