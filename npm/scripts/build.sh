#!/bin/sh
# Builds the two WebAssembly modules into npm/dist and copies in the Go
# runtime glue (wasm_exec.js) of the same Go toolchain, which the modules need
# to match, and the licence files. Run from anywhere: npm run build.
set -eu

here=$(cd "$(dirname "$0")/.." && pwd)
root=$(cd "$here/.." && pwd)
dist="$here/dist"

rm -rf "$dist" "$here/licenses"
mkdir -p "$dist" "$here/licenses"

cd "$root"
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$dist/gopdfrab.wasm" ./wasm/
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o "$dist/gopdfrab-verify.wasm" ./wasm/verify/

goroot=$(go env GOROOT)
if [ -f "$goroot/lib/wasm/wasm_exec.js" ]; then
	cp "$goroot/lib/wasm/wasm_exec.js" "$dist/wasm_exec.js" # Go 1.24 and later
else
	cp "$goroot/misc/wasm/wasm_exec.js" "$dist/wasm_exec.js"
fi
cp "$goroot/LICENSE" "$here/licenses/go-LICENSE.txt"

cp "$root/LICENSE" "$root/NOTICE" "$here/"
cp "$root/internal/fontsubst/fonts/OFL.txt" "$here/licenses/OFL.txt"
cp "$root/internal/arlington/testdata/LICENSE" "$here/licenses/arlington-LICENSE.txt"

ls -l "$dist"
