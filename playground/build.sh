set -eu
out=dist/zacscript
mkdir -p "$out"
GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o "$out/zacscript.wasm" ..
cp index.html "$out/"
# Keep worker startup independent of a second script request through the portal.
for worker in worker.js analysis-worker.js; do
  cat "$(go env GOROOT)/lib/wasm/wasm_exec.js" runtime.js "$worker" > "$out/$worker"
done
cat ../LICENSE ../THIRD_PARTY_NOTICES.md "$(go env GOROOT)/LICENSE" node_modules/@*/*/LICENSE node_modules/*/LICENSE > "$out/licenses.txt"
esbuild app.js --bundle --minify --loader:.woff2=file --loader:.webp=file --outdir="$out"
