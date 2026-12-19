package main

import (
	"encoding/json"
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

// explainDraft uses the same compiler analysis and versioned report as -explain.
// It never runs user code, even if the draft has side effects or an infinite loop.
func explainDraft(_ js.Value, args []js.Value) any {
	source := args[0].String()
	const limit = 64 * 1024
	if len(source) > limit {
		return map[string]any{"error": "Source exceeds 64 KiB."}
	}
	vm := VM{Contracts: true, sourcePath: "main.zac"}
	var chunk Chunk
	analysis := newMutationAnalysis()
	firstError := ""
	if !compileSource(source, &chunk, &vm, nil, func(span sourceSpan, message string) {
		if firstError == "" {
			firstError = message
		}
	}, analysis) {
		return map[string]any{"error": "Fix compiler errors before explaining effects. " + firstError}
	}
	report := mutationReport{SchemaVersion: 1, Entries: analysis.explanations(chunk.source)}
	data, err := json.Marshal(report)
	if err != nil {
		return map[string]any{"error": "Could not encode mutation analysis."}
	}
	if len(data) > limit {
		return map[string]any{"error": "Effects report exceeds 64 KiB. Try a smaller draft."}
	}
	return map[string]any{"report": string(data)}
}

func main() {
	if js.Global().Get("analysisOnly").Truthy() {
		js.Global().Set("analyzeDraft", js.FuncOf(analyzeDraft))
		js.Global().Set("explainDraft", js.FuncOf(explainDraft))
		select {}
	}
	vm := VM{sourcePath: "main.zac", excerpts: true, Contracts: !js.Global().Get("contractsEnabled").Equal(js.ValueOf(false))}
	source := js.Global().Get("source").String()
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
