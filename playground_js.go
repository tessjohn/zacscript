package main

import (
	"os"
	"syscall/js"
	"unicode/utf16"
	"unicode/utf8"
)

func analyzeDraft(_ js.Value, args []js.Value) any {
	source := args[0].String()
	vm := VM{Contracts: true, sourcePath: "main.zac"}
	var offsets []int
	var diagnostics []any
	compileWithReporter(source, &Chunk{}, &vm, nil, func(span sourceSpan, message string) {
		// Bound the number of decorations sent to the editor on each keystroke.
		if len(diagnostics) >= 100 {
			return
		}
		// CodeMirror indexes UTF-16 units. Only build the byte map for invalid drafts.
		if offsets == nil {
			offsets = make([]int, len(source)+1)
			units := 0
			for i, r := range source {
				offsets[i] = units
				units += utf16.RuneLen(r)
				// A scanner error can stop at the first byte of a non-ASCII token.
				for j := 1; j < utf8.RuneLen(r); j++ {
					offsets[i+j] = units
				}
			}
			offsets[len(source)] = units
		}
		diagnostics = append(diagnostics, map[string]any{
			"from": offsets[span.start], "to": offsets[span.end], "severity": "error", "message": message,
		})
	})
	return diagnostics
}

func main() {
	if js.Global().Get("analysisOnly").Truthy() {
		js.Global().Set("analyzeDraft", js.FuncOf(analyzeDraft))
		select {}
	}
	vm := VM{sourcePath: "main.zac", excerpts: true, Contracts: !js.Global().Get("contractsEnabled").Equal(js.ValueOf(false))}
	source := js.Global().Get("source").String()
	if js.Global().Get("effectsOnly").Truthy() {
		// Like -explain, analyze the ordinary program without executing it.
		var chunk Chunk
		analysis := newMutationAnalysis()
		if !compileSource(source, &chunk, &vm, nil, nil, analysis) {
			os.Exit(65)
		}
		printMutationExplanations(vm.sourcePath, analysis.explanations(chunk.source))
		return
	}
	vm.Strict = js.Global().Get("strictEnabled").Truthy()
	if js.Global().Get("checkOnly").Truthy() {
		var lint *globalLint
		if js.Global().Get("lintEnabled").Truthy() {
			lint = &globalLint{declarations: make(map[string]struct{})}
		}
		if !vm.checkSource(source, lint) {
			os.Exit(65)
		}
		return
	}
	if js.Global().Get("testOnly").Truthy() {
		if code := runDocTests(source, "main.zac", vm); code != 0 {
			os.Exit(code)
		}
		return
	}
	switch vm.Interpret(source) {
	case InterpretCompileError:
		os.Exit(65)
	case InterpretRuntimeError:
		os.Exit(70)
	}
}
