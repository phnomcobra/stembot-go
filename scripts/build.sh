#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN_DIR="$REPO_ROOT/bin"

mkdir -p "$BIN_DIR"

pushd "$REPO_ROOT" >/dev/null
for dir in cmd/*/; do
    name="$(basename "$dir")"
    echo "Building $name..."
    go build -o "$BIN_DIR/$name" "./cmd/$name"
done
popd >/dev/null

echo "Built binaries in $BIN_DIR:"
ls -1 "$BIN_DIR"
