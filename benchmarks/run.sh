#!/usr/bin/env bash
# Compare VM execution using the same harness and programs for both builds.
set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
  echo 'Usage: benchmarks/run.sh check|run [all|micro|awfy|apps]
       benchmarks/run.sh compare REF [all|micro|awfy|apps]
       benchmarks/run.sh resources|startup|memory|gc|dashboard' >&2
  exit 64
}

mode=${1:-}
base=
case $mode in
  dashboard|resources|startup|memory|gc)
    [[ $# == 1 ]] || usage
    exec python3 benchmarks/measure.py "$mode" ;;
  check|run) shift ;;
  compare)
    [[ $# -ge 2 ]] || usage
    base=$(git rev-parse --verify --end-of-options "$2^{commit}")
    shift 2 ;;
  *) usage ;;
esac
[[ $# -le 1 ]] || usage
suite=${1:-all}
case $suite in
  all)   select_bench=(-test.bench '^BenchmarkPrograms$') ;;
  micro) select_bench=(-test.bench '^BenchmarkPrograms$' -test.skip '^BenchmarkPrograms$/^(awfy|apps)$') ;;
  awfy|apps) select_bench=(-test.bench "^BenchmarkPrograms$/^$suite$") ;;
  *) usage ;;
esac

if [[ $mode == check ]]; then
  exec go test -run '^$' "${select_bench[@]}" -benchtime=1x -count=1 .
fi

duration=${BENCHTIME:-1s}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go test -c -o "$tmp/current" .
builds=(current)
if [[ -n $base ]]; then
  mkdir "$tmp/src"
  git archive "$base" | tar -x -C "$tmp/src"
  cp programs_bench_test.go "$tmp/src/"
  (cd "$tmp/src" && go test -c -o "$tmp/base" .)
  builds=(base current)
fi

mkdir -p benchmarks/results
out=$(mktemp -d "benchmarks/results/$(date -u +%Y%m%dT%H%M%SZ)-$suite-XXXXXX")
echo "Results: $out"
{
  echo "current: working tree at $(git rev-parse HEAD)"
  echo "base: ${base:-none}"
  echo "suite: $suite, 10 samples, $duration per benchmark, 1 untimed iteration"
  go version
  uname -srm
  git status --short
  echo 'Current source, harness and input blob IDs:'
  for f in go.mod *.go benchmarks/{micro,awfy,apps}/*.zac; do
    echo "$(git hash-object "$f") $f"
  done
} > "$out/metadata.txt"

# Fresh processes, serial execution, alternating which build goes first.
for round in {1..10}; do
  echo "Round $round/10" >&2
  for build in "${builds[@]}"; do
    "$tmp/$build" -test.run '^$' "${select_bench[@]}" -test.benchmem -test.benchtime "$duration" >> "$out/$build.txt" || {
      tail -30 "$out/$build.txt" >&2
      exit 1
    }
  done
  if [[ -n $base ]]; then builds=("${builds[1]}" "${builds[0]}"); fi
done

files=("current=$out/current.txt")
if [[ -n $base ]]; then files=("base=$out/base.txt" "${files[@]}"); fi
go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261209194708-331cfee220ce "${files[@]}" | tee "$out/summary.txt"
