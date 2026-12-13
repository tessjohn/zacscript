package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkPrograms runs each benchmarks/*.zac and benchmarks/awfy/*.zac
// program, compiled once. Only execution is timed. Each program asserts its
// own result, so a VM change that computes the wrong answer fails instead of
// looking faster.
func BenchmarkPrograms(b *testing.B) {
	micro, _ := filepath.Glob("benchmarks/*.zac")
	awfy, _ := filepath.Glob("benchmarks/awfy/*.zac")
	paths := append(micro, awfy...)
	if len(paths) == 0 {
		b.Fatal("no benchmark programs in benchmarks/")
	}
	for _, path := range paths {
		source, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}
		name := strings.TrimSuffix(strings.TrimPrefix(path, "benchmarks/"), ".zac")
		b.Run(name, func(b *testing.B) {
			vm := VM{sourcePath: path}
			var chunk Chunk
			if !compile(string(source), &chunk, &vm, nil) {
				b.Fatalf("could not compile %s", path)
			}
			b.ReportAllocs()
			for b.Loop() {
				if vm.interpretChunk(&chunk, true) != InterpretOK {
					vm.reportRuntimeError()
					b.Fatalf("%s failed", path)
				}
			}
		})
	}
}
