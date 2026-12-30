#!/usr/bin/env bash
# Builds everything except the Android app into dist/. Needs only Go.
# With "wasm", builds only the web files and the HTML versions.
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(cat VERSION)
flags=(-trimpath -ldflags "-s -w -X main.version=$version")
export CGO_ENABLED=0

cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/generated/
GOOS=js GOARCH=wasm go build "${flags[@]}" -o web/generated/geodice.wasm ./cmd/geodice-wasm
mkdir -p dist
go run ./scripts/singlepage dist
[ "${1:-}" = wasm ] && exit 0

# Icon, version details and high-DPI support for the Windows programs.
go run ./scripts/icon cmd/geodice/icon.png
for c in geodice geodice-cli geodice-server; do
  go tool go-winres simply --arch amd64 --out "cmd/$c/rsrc" \
    --manifest "$([ $c = geodice ] && echo gui || echo cli)" --icon cmd/geodice/icon.png \
    --product-name geodice --file-description "$c: places as six words" --original-filename "$c.exe" \
    --product-version "$version" --file-version "$version" --copyright "MIT licence"
done

export GOARCH=amd64
GOOS=windows go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$version" -o dist/geodice.exe ./cmd/geodice
GOOS=windows go build "${flags[@]}" -o dist/geodice-cli.exe ./cmd/geodice-cli
GOOS=windows go build "${flags[@]}" -o dist/geodice-server.exe ./cmd/geodice-server
GOOS=linux go build "${flags[@]}" -o dist/geodice-server-linux-amd64 ./cmd/geodice-server
cd dist && sha256sum geodice* > SHA256SUMS && cat SHA256SUMS
