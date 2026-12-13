#!/usr/bin/env bash
# Compare Zacscript with other languages on one benchmark, using hyperfine.
# Usage, from the repository root:  benchmarks/compare/run.sh fib
# Benchmarks: fib, loop, map, objects, strings.
# Implementations that are not installed are skipped. Every version computes
# the same result; check the printed output once before trusting the times.
set -euo pipefail

bench=${1:?usage: benchmarks/compare/run.sh fib|loop|map|objects|strings}
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT

go build -o "$bin/zac" "$root"
(cd "$here/go" && go build -o "$bin/go-bench" .)
commands=(-n zacscript "$bin/zac $here/$bench.zac" -n go "$bin/go-bench $bench")

if command -v rustc >/dev/null; then
  rustc -O -o "$bin/rust-bench" "$here/rust/main.rs"
  commands+=(-n rust "$bin/rust-bench $bench")
fi
add() { # name, executable, file
  if command -v "$2" >/dev/null && [ -f "$here/$3" ]; then commands+=(-n "$1" "$2 $here/$3"); fi
}
add cpython python3 "$bench.py"
add ruby ruby "$bench.rb"
add lua5.4 lua5.4 "$bench.lua"
add luajit luajit "$bench.lua"
add node node "$bench.js"
if command -v javac >/dev/null && [ "$bench" = fib -o "$bench" = loop ]; then
  javac -d "$bin" "$here/java/Bench.java"
  commands+=(-n java "java -cp $bin Bench $bench")
fi

hyperfine -N --warmup 1 --runs 5 "${commands[@]}"
