package main

import (
	"os"
	"syscall/js"
)

// Each worker runs one script, with the same diagnostics as a CLI file.
func main() {
	vm := VM{sourcePath: "main.zac", excerpts: true, Contracts: true}
	switch vm.Interpret(js.Global().Get("source").String()) {
	case InterpretCompileError:
		os.Exit(65)
	case InterpretRuntimeError:
		os.Exit(70)
	}
}
