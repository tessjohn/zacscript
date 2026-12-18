package main

import (
	"fmt"
	"os"
	"strings"
)

// runDocTests runs each "/// assert" comment line in a fresh VM containing
// only the file's declarations, the way Rust runs documentation tests.
func runDocTests(source, path string, options VM) int {
	setup := func() (*VM, InterpretResult) {
		vm := &VM{sourcePath: path, excerpts: options.excerpts, TraceExecution: options.TraceExecution, Contracts: options.Contracts, declarationsOnly: true}
		result := vm.interpretSource(source, nil)
		vm.declarationsOnly = false
		return vm, result
	}
	switch vm, result := setup(); result {
	case InterpretCompileError:
		return 65
	case InterpretRuntimeError:
		vm.reportRuntimeError()
		return 70
	}

	// The file compiled, so scanning it again reaches EOF without errors.
	scanner := NewScanner(source)
	lines := strings.Split(scanner.Source, "\n")
	for scanner.ScanToken().Type != TokenEOF {
	}
	passed, failed := 0, 0
	for _, comment := range scanner.docComments {
		if !hasAssert(comment.text) {
			continue // Documentation, not a test.
		}
		vm, _ := setup()
		// Preserve the assertion's original position without executing earlier code.
		line := lines[comment.line-1]
		prefix := line[:strings.LastIndex(line, comment.text)]
		padding := strings.Map(func(r rune) rune {
			if r == '\t' {
				return r
			}
			return ' '
		}, prefix)
		if vm.interpretSource(strings.Repeat("\n", comment.line-1)+padding+comment.text, nil) == InterpretOK {
			passed++
		} else {
			failed++
			fmt.Fprintf(os.Stderr, "FAIL line %d: %s\n", comment.line, comment.text)
		}
	}
	if failed > 0 {
		fmt.Printf("%d passed, %d failed.\n", passed, failed)
		return 1
	}
	fmt.Printf("%d passed.\n", passed)
	return 0
}

// hasAssert reports whether a doc comment contains an assert keyword.
func hasAssert(text string) bool {
	scanner := NewScanner(text)
	for {
		switch scanner.ScanToken().Type {
		case TokenAssert:
			return true
		case TokenEOF:
			return false
		}
	}
}

func (vm *VM) reportRuntimeError() {
	if !vm.reported {
		fmt.Fprintln(os.Stderr, "Runtime error while executing source.")
	}
}
