# Historical VM samples

Each pair contains ten samples of nine workloads per build. These files predate the current warm-up, application workloads and string verification. They have no recorded source snapshots for the intermediate builds. You can check the reported statistics, but cannot reconstruct or isolate each optimization from these files. The dashboard excludes these undated experiments.

From the repository root, replay the original comparisons in order:

```sh
for stage in values stack guards; do
  go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261209194708-331cfee220ce \
    benchmarks/history/stages/"$stage"-before.txt \
    benchmarks/history/stages/"$stage"-after.txt
done
```

The `sec/op` geometric mean changes are −39.50%, −14.91% and −37.64%. Each pair has a separate baseline. For an executable comparison of the combined VM changes, see [Performance](../../../docs/performance.md).
