package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAOT(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	zac := filepath.Join(dir, "zacscript")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", zac, ".").CombinedOutput(); err != nil {
		t.Fatalf("build zacscript: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		name, source, failure string
	}{
		{"loop", "", ""},
		{"calls", "", ""},
		{"control", `fun scale(x: num, y: num): num { return -x * y / 2; }
			var result = 0;
			for (var i = 0; i <= 5; i = i + 1) {
				if (i != 3 and i >= 1) result = result + scale(i, 3);
			}
			print result; print !0; print nil == false; print 1 / 0; print 0 / 0;`, ""},
		{"expression", `3 > 2 ? 4 : 9`, ""},
		{"assert", `print 1; assert false, "oops"; print 2;`, "Assertion failed: oops."},
		{"dynamic", `fun twice(n) { return n + n; } print twice(false);`, "TypeError"},
		{"redeclare", `fun set(v){ x=v; } var x=1; set(2); print x; var x=false; set(true); print x; set(3);`, "TypeError"},
		{"unsupported", `fun f() { return "text"; }`, "unsupported"},
		{"permissions", `fun f(mut n) { return n; } var alias = f; print alias(1);`, "unsupported"},
		{"native", `print clock();`, "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join("benchmarks", "micro", tc.name+".zac")
			if tc.source != "" {
				path = filepath.Join(dir, tc.name+".zac")
				if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var stderr bytes.Buffer
			emit := exec.CommandContext(ctx, zac, "-emit-go", path)
			emit.Stderr = &stderr
			program, err := emit.Output()
			if tc.failure == "unsupported" {
				if emit.ProcessState.ExitCode() != 65 || len(program) != 0 || !strings.Contains(stderr.String(), tc.failure) {
					t.Fatalf("expected rejection without output; got %v, %d bytes, %s", err, len(program), &stderr)
				}
				return
			}
			if err != nil {
				t.Fatalf("emit: %v: %s", err, &stderr)
			}
			file, bin := filepath.Join(dir, tc.name+".go"), filepath.Join(dir, tc.name)
			if err := os.WriteFile(file, program, 0600); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, file).CombinedOutput(); err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			vm := exec.CommandContext(ctx, zac, path)
			want, _ := vm.Output()
			run := exec.CommandContext(ctx, bin)
			stderr.Reset()
			run.Stderr = &stderr
			got, err := run.Output()
			status := 0
			if tc.failure != "" {
				status = 70
			}
			if vm.ProcessState.ExitCode() != status || run.ProcessState.ExitCode() != status || !bytes.Equal(got, want) || !strings.Contains(stderr.String(), tc.failure) {
				t.Fatalf("VM: %v %q; generated: %v %q %s", vm.ProcessState, want, err, got, &stderr)
			}
		})
	}
}
