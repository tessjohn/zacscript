package main

import (
	"fmt"
	"io"
	"maps"
)

type globalLint struct {
	warnings     []string
	declarations map[string]struct{}
	references   []Token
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
}
