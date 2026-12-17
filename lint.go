package main

import (
	"fmt"
	"io"
	"maps"
	"os"
)

type globalLint struct {
	emitted      int
	warnings     []string
	declarations map[string]struct{}
	references   []Token
}

func (vm *VM) checkSource(source string, lint *globalLint) bool {
	var chunk Chunk
	if !compile(source, &chunk, vm, lint) {
		return false
	}
	if lint != nil {
		lint.warn(os.Stderr, vm, chunk.source)
	}
	if lint == nil || lint.emitted == 0 {
		fmt.Fprintln(os.Stderr, "May the Force be with you.")
	} else {
		lint.flushSummary(os.Stderr)
	}
	return true
}

func (lint *globalLint) warn(output io.Writer, vm *VM, source *sourceFile) {
	for _, warning := range lint.warnings {
		fmt.Fprintln(output, warning)
	}
	known := vm.visibleGlobals()
	maps.Copy(known, lint.declarations)
	warned := make(map[string]struct{})
	for _, reference := range lint.references {
		name := reference.Lexeme
		if _, declared := known[name]; declared {
			continue
		}
		if _, alreadyWarned := warned[name]; alreadyWarned {
			continue
		}
		warned[name] = struct{}{}
		fmt.Fprintf(output, "[line %d] Warning: Undefined global '%s'.", reference.Line, name)
		offset := uint32(reference.start)
		ref := source.lookups[offset]
		if suggestion := ref.suggestion(known); suggestion != "" {
			fmt.Fprintf(output, " Did you mean '%s'?", suggestion)
			ref.warned = suggestion
			source.lookups[offset] = ref
		}
		fmt.Fprintln(output)
	}
	lint.emitted = len(lint.warnings) + len(warned)
}

func (lint *globalLint) flushSummary(output io.Writer) {
	if lint == nil || lint.emitted == 0 {
		return
	}
	noun := "warnings"
	if lint.emitted == 1 {
		noun = "warning"
	}
	fmt.Fprintf(output, "\n%d %s.\n\nI have a bad feeling about this.\n", lint.emitted, noun)
	lint.emitted = 0
}
