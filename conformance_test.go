package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Fixture comments use the Crafting Interpreters test format, so upstream Lox
// files run unchanged. Zacscript fixtures may also name CLI flags.
var (
	expectOutput       = regexp.MustCompile(`// expect: ?(.*)`)
	expectError        = regexp.MustCompile(`// (Error.*)`)
	expectErrorLine    = regexp.MustCompile(`// \[((java|c) )?line (\d+)\] (Error.*)`)
	expectRuntimeError = regexp.MustCompile(`// expect runtime error: (.+)`)
	fixtureFlags       = regexp.MustCompile(`^// flags: (.+)`)
	reportedError      = regexp.MustCompile(`^\[line (\d+)\] (Error.+)`)
	reportedLocation   = regexp.MustCompile(`^  --> .*:(\d+):\d+$`)
	errorKind          = regexp.MustCompile(`^[A-Z][A-Za-z]*: `)
)

type fixture struct {
	flags        []string
	output       []string
	errors       map[string]bool
	runtimeError string
	runtimeLine  int
	status       int
}

func parseFixture(path string) (fixture, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return fixture{}, err
	}
	f := fixture{errors: make(map[string]bool)}
	for i, line := range strings.Split(string(source), "\n") {
		number := i + 1
		if m := fixtureFlags.FindStringSubmatch(line); m != nil {
			f.flags = strings.Fields(m[1])
		} else if m := expectOutput.FindStringSubmatch(line); m != nil {
			f.output = append(f.output, m[1])
		} else if m := expectError.FindStringSubmatch(line); m != nil {
			f.errors[fmt.Sprintf("[%d] %s", number, m[1])] = true
		} else if m := expectErrorLine.FindStringSubmatch(line); m != nil {
			// jlox and clox recover from some syntax errors differently.
			if m[2] != "java" {
				f.errors["["+m[3]+"] "+m[4]] = true
			}
		} else if m := expectRuntimeError.FindStringSubmatch(line); m != nil {
			f.runtimeError, f.runtimeLine = m[1], number
		}
	}
	switch {
	case len(f.errors) > 0 && f.runtimeError != "":
		return f, errors.New("expects both compile and runtime errors")
	case len(f.errors) > 0:
		f.status = 65
	case f.runtimeError != "":
		f.status = 70
	}
	return f, nil
}

// check returns every difference between a run and the fixture's
// expectations. Lox runtime errors omit Zacscript's error kind prefix.
func (f fixture) check(stdout, stderr string, status int, lox bool) []string {
	var problems []string
	if status != f.status {
		problems = append(problems, fmt.Sprintf("exit status %d, want %d", status, f.status))
	}
	output := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if stdout == "" {
		output = nil
	}
	for i := 0; i < max(len(output), len(f.output)); i++ {
		switch {
		case i >= len(f.output):
			problems = append(problems, fmt.Sprintf("unexpected output %q", output[i]))
		case i >= len(output):
			problems = append(problems, fmt.Sprintf("missing output %q", f.output[i]))
		case output[i] != f.output[i]:
			problems = append(problems, fmt.Sprintf("output %q, want %q", output[i], f.output[i]))
		}
	}
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if f.runtimeError != "" {
		message := lines[0]
		if lox {
			message = errorKind.ReplaceAllString(message, "")
		}
		if message != f.runtimeError {
			problems = append(problems, fmt.Sprintf("runtime error %q, want %q", lines[0], f.runtimeError))
		}
		if len(lines) < 2 || reportedLocation.FindStringSubmatch(lines[1]) == nil {
			problems = append(problems, "runtime error has no location")
		} else if line := reportedLocation.FindStringSubmatch(lines[1])[1]; line != strconv.Itoa(f.runtimeLine) {
			problems = append(problems, fmt.Sprintf("runtime error on line %s, want %d", line, f.runtimeLine))
		}
		return problems
	}
	found := make(map[string]bool)
	for _, line := range lines {
		if m := reportedError.FindStringSubmatch(line); m != nil {
			reported := "[" + m[1] + "] " + m[2]
			if !f.errors[reported] {
				problems = append(problems, "unexpected compile error "+reported)
			}
			found[reported] = true
		} else if line != "" && !reportedLocation.MatchString(line) {
			problems = append(problems, "unexpected stderr "+strconv.Quote(line))
		}
	}
	for expected := range f.errors {
		if !found[expected] {
			problems = append(problems, "missing compile error "+expected)
		}
	}
	return problems
}

// readDivergences lists the upstream fixtures Zacscript deliberately or
// currently fails, keyed by path, with the reason.
func readDivergences(t *testing.T, path string) map[string]string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	divergences := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, ok := strings.Cut(line, " ")
		if !ok || strings.TrimSpace(reason) == "" {
			t.Fatalf("%s: %q needs a path and a reason", path, line)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		divergences[name] = strings.TrimSpace(reason)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return divergences
}

// TestConformance runs every fixture under testdata/conformance through the
// CLI. Zacscript's own fixtures must all pass. An upstream Lox fixture must
// pass unless DIVERGENCES lists it, and then it must still fail, so the list
// shrinks as soon as a difference is fixed.
func TestConformance(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "zacscript")
	if output, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	root := filepath.Join("testdata", "conformance")
	lox := filepath.Join(root, "lox")
	divergences := readDivergences(t, filepath.Join(lox, "DIVERGENCES"))
	var paths []string
	for _, pattern := range []string{"lox/*.lox", "lox/*/*.lox", "zacscript/*.zac"} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, matches...)
	}
	for _, path := range paths {
		name, _ := filepath.Rel(root, path)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, err := parseFixture(path)
			if err != nil {
				t.Fatal(err)
			}
			runCtx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(runCtx, binary, append(f.flags, path)...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			status := 0
			var exit *exec.ExitError
			if err := cmd.Run(); errors.As(err, &exit) {
				status = exit.ExitCode()
			} else if err != nil {
				t.Fatalf("run: %v", err)
			}
			upstream, _ := filepath.Rel(lox, path)
			isLox := !strings.HasPrefix(upstream, "..")
			problems := f.check(stdout.String(), stderr.String(), status, isLox)
			if runCtx.Err() != nil {
				problems = append(problems, "timed out")
			}
			reason, divergent := divergences[filepath.ToSlash(upstream)]
			switch {
			case divergent && len(problems) == 0:
				t.Errorf("now passes; remove it from DIVERGENCES (%s)", reason)
			case !divergent && len(problems) > 0:
				t.Errorf("%s\nstdout:\n%s\nstderr:\n%s", strings.Join(problems, "\n"), stdout.String(), stderr.String())
			}
		})
	}
}
