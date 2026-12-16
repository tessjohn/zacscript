set -eu
out=dist/zacscript
mkdir -p "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o "$out/zacscript.wasm" ..
cp index.html landscape.svg "$out/"
# Keep worker startup independent of a second script request through the portal.
cat "$(go env GOROOT)/lib/wasm/wasm_exec.js" worker.js > "$out/worker.js"
cat "$(go env GOROOT)/LICENSE" node_modules/@*/*/LICENSE node_modules/*/LICENSE > "$out/licenses.txt"
esbuild app.js --bundle --minify --loader:.woff2=file --outdir="$out"
