# Compact runtime values

**Status** Implemented. The VM copies 32 bytes per `Value` on amd64, down from 72. A table entry holds two values and shrank from 152 to 72 bytes.

## One object reference is enough

The stack, constants, lists and tables all store [values](../../value.go) by value. Previously every number carried seven empty object pointers. Keep numbers, booleans and native IDs inline. For an object, store only the Go pointer matching its kind in `ref`. Leave the zero value as Zacscript `nil`.

Go's checked type assertions return a nil pointer when code probes for a different object type. The [24-byte model](../performance.md) saves another eight bytes but requires unsafe pointer conversions. An incorrect conversion could interpret a class as an instance. Keep Go's type checks unless a measured benefit justifies that risk.

Go still sees the pointer. Both Zacscript collectors still need to trace reachable strings through object graphs, including cyclic lists and exception causes. Keep canonical string identity, live stack roots and snapshot ownership as specified in ADRs 0004, 0005, 0013 and 0019. This change leaves stack clearing, bytecode and exception handling alone.

## Historical measurements

The [archived samples](../../benchmarks/history/stages) compare the recorded `f782abe` baseline with an intermediate build on a two-vCPU Linux amd64 machine, Go 1.27.4. The value-only source revision was not preserved. The samples verify the medians and statistics, but cannot establish how much of the change came from the layout alone. All reductions except strings had p < 0.001.

| Program | Before (ms) | After (ms) | Time saved |
|---|---:|---:|---:|
| calls | 5.91 | 3.78 | 36% |
| lists | 72.94 | 31.62 | 57% |
| loop | 27.51 | 14.19 | 48% |
| maps | 25.42 | 14.48 | 43% |
| objects | 29.48 | 19.17 | 35% |
| strings | 6.73 | 6.55 | Inconclusive (p = 0.143) |
| awfy/list | 10.81 | 6.41 | 41% |
| awfy/sieve | 8.59 | 4.21 | 51% |
| awfy/towers | 21.52 | 15.59 | 28% |

The geometric mean of execution times fell 39.5%. Lists allocated 8.36 MiB per run instead of 19.10 MiB, and maps allocated 4.51 MiB instead of 9.51 MiB. The string benchmark still copies and hashes each growing concatenation result.
