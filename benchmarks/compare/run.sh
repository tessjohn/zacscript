#!/usr/bin/env bash
# Compare Zacscript with other languages on one benchmark, using hyperfine.
# Usage, from the repository root:  benchmarks/compare/run.sh fib
# Benchmarks: fib, loop, map, objects, strings.
# Each process includes startup. Validate every implementation before timing.
set -euo pipefail

bench=${1:-}
case $bench in
  fib)     expected=832040 ;;
  loop)    expected=199999990000000 ;;
  map)     expected=999999000000 ;;
  objects) expected=2000001000000 ;;
  strings) expected=20000 ;;
  *) echo 'usage: benchmarks/compare/run.sh fib|loop|map|objects|strings' >&2; exit 64 ;;
esac
command -v hyperfine >/dev/null || { echo 'Install hyperfine to time CLI programs.' >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT

commands=()
register() {
  local name=$1 answer command
  shift
  answer=$("$@")
  # Zacscript may print large integer answers in scientific notation.
  if ! awk -v want="$expected" 'NR != 1 || !/^[0-9]+([.][0-9]+)?([eE][+-]?[0-9]+)?$/ || $0+0 != want+0 {exit 1}' <<< "$answer"; then
    echo "$name: expected $expected, got '$answer'; refusing to time $bench" >&2
    exit 1
  fi
  printf -v command '%q ' "$@"
  commands+=(-n "$name" "$command")
}

(cd "$root" && go build -o "$bin/zac" .)
(cd "$here/go" && go build -o "$bin/go-bench" .)
register zacscript "$bin/zac" "$here/$bench.zac"
if [[ $bench == fib || $bench == loop ]]; then
  "$bin/zac" -emit-go "$here/$bench.zac" > "$bin/generated.go"
  go build -o "$bin/generated" "$bin/generated.go"
  register zacscript-aot "$bin/generated"
fi
register go "$bin/go-bench" "$bench"

if command -v rustc >/dev/null; then
  rustc -O -o "$bin/rust-bench" "$here/rust/main.rs"
  register rust "$bin/rust-bench" "$bench"
fi
add() { # name, executable, file
  if command -v "$2" >/dev/null && [[ -f $here/$3 ]]; then register "$1" "$2" "$here/$3"; fi
}
add cpython python3 "$bench.py"
add ruby ruby "$bench.rb"
add lua5.4 lua5.4 "$bench.lua"
add luajit luajit "$bench.lua"
add node node "$bench.js"
if command -v javac >/dev/null && command -v java >/dev/null && [[ $bench == fib || $bench == loop ]]; then
  javac -d "$bin" "$here/java/Bench.java"
  register java java -cp "$bin" Bench "$bench"
fi

mkdir -p "$root/benchmarks/results"
out=$(mktemp -d "$root/benchmarks/results/$(date -u +%Y%m%dT%H%M%SZ)-cli-$bench-XXXXXX")
echo "Results: $out"
{
  echo "workload: $bench, expected: $expected, 2 warmups, 10 processes, includes startup"
  git -C "$root" rev-parse HEAD
  git -C "$root" status --short
  uname -srm
  go version
  hyperfine --version
  for tool in python3 ruby node rustc; do
    if command -v "$tool" >/dev/null; then "$tool" --version; fi
  done
  for tool in lua5.4 luajit; do
    if command -v "$tool" >/dev/null; then "$tool" -v 2>&1; fi
  done
  for tool in javac java; do
    if command -v "$tool" >/dev/null; then "$tool" -version 2>&1; fi
  done
} > "$out/metadata.txt"
hyperfine -N --warmup 2 --runs 10 --export-json "$out/times.json" "${commands[@]}"
