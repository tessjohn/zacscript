package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Compile once and run one untimed correctness check before measuring the
// warmed VM. Each program must assert its result on every iteration.
func BenchmarkPrograms(b *testing.B) {
	for _, suite := range []string{"micro", "awfy", "apps"} {
		paths, err := filepath.Glob(filepath.Join("benchmarks", suite, "*.zac"))
		if err != nil {
			b.Fatal(err)
		}
		if len(paths) == 0 {
			b.Fatalf("no programs in benchmarks/%s", suite)
		}
		for _, path := range paths {
			// Preserve the names in historical benchstat files.
			name := strings.TrimSuffix(filepath.Base(path), ".zac")
			if suite != "micro" {
				name = suite + "/" + name
			}
			b.Run(name, func(b *testing.B) { benchmarkProgram(b, path) })
		}
	}
}

func benchmarkProgram(b *testing.B, path string) {
	source, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	vm := VM{sourcePath: path}
	var chunk Chunk
	if !compile(string(source), &chunk, &vm, nil) {
		b.Fatalf("could not compile %s", path)
	}
	run := func() {
		if vm.interpretChunk(&chunk, true) != InterpretOK {
			vm.reportRuntimeError()
			b.Fatalf("%s failed", path)
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}
