#!/usr/bin/env bash

# Builds the playground's WASM module as docs/static/playground/assets/shoutrrr.wasm.gz
# and copies Go's wasm_exec.js beside it.
#
# The module is stored compressed because Cloudflare Pages serves no file over
# 25 MiB, and the uncompressed module comes close to that. The playground
# decompresses it in the browser.
#
# The build leaves out version control information, so the module is the same
# byte for byte when the Go code is unchanged, and gzip leaves out the file name
# and time for the same reason. A published version then adds no new module.

set -euo pipefail

cd "$(dirname "$0")/.."
assets=docs/static/playground/assets

mkdir -p "$assets"

GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -ldflags="-s -w" \
  -o "$assets/shoutrrr.wasm" ./tools/playground

# gzip replaces shoutrrr.wasm with shoutrrr.wasm.gz.
gzip -9 --no-name --force "$assets/shoutrrr.wasm"

cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$assets/"
