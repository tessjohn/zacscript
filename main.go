//go:build !js

package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const philosophyText = `The Philosophy of ZacScript
--------------------------

No inheritance. Just delegation.
Delegate responsibilities, not surprises.

Trust but verify.
Don't defend against everything. Agree on what must be true.

It is what it is.
Failure is inevitable. Recovery is a decision.

It's not procrastination. It's defer.
If someone else can do it, delegate it.
If it can wait, defer it.
Either way, make sure it gets done.

Nothing consequential should be hidden in plain sight.
Make consequences visible, not syntax louder.

Why should a programming language be boring?
Correctness is non-negotiable. Boredom is optional.

ZacScript takes programming seriously, just not itself.
`

func main() {
	flags := flag.NewFlagSet("zacscript", flag.ContinueOnError)
	philosophy := flags.Bool("philosophy", false, "why ZacScript is the way it is")
	trace := flags.Bool("trace", false, "show the stack and each instruction before execution")
	lint := flags.Bool("lint", false, "warn about risky rescues, undefined globals and ambiguous forwarding in script files")
	test := flags.Bool("test", false, "run the file's /// assert tests instead of the file")
	check := flags.Bool("check", false, "compile a script without running it")
	strict := flags.Bool("strict", false, "require explicit mutation permissions in a script")
	explain := flags.Bool("explain", false, "explain possible mutations without running the script")
	asJSON := flags.Bool("json", false, "write -explain results as JSON")
	emitGo := flags.Bool("emit-go", false, "write standalone Go source for the experimental numeric subset")
	debug := flags.Bool("debug", false, "enable development checks and source excerpts")
	contracts := flags.Bool("contracts", false, "check require and ensure (default on with -debug or -test)")
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: zacscript [-strict] [-trace] [-lint] [-debug] [-contracts=true|false] [path]")
		fmt.Fprintln(os.Stderr, "       zacscript -test [-trace] [-contracts=true|false] path")
		fmt.Fprintln(os.Stderr, "       zacscript -check [-strict] [-lint] [-contracts=true|false] path")
		fmt.Fprintln(os.Stderr, "       zacscript -explain [-json] path[:line]")
		fmt.Fprintln(os.Stderr, "       zacscript -emit-go path")
		fmt.Fprintln(os.Stderr, "       zacscript --philosophy")
		flags.PrintDefaults()
	}
	if err := flags.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(64)
	}

	if *philosophy {
		if flags.NArg() != 0 || flags.NFlag() != 1 {
			flags.Usage()
			os.Exit(64)
		}
		fmt.Print(philosophyText)
		return
	}

	stderr, err := os.Stderr.Stat()
	vm := VM{Strict: *strict, TraceExecution: *trace, Contracts: *debug || *test, excerpts: *debug || (err == nil && stderr.Mode()&os.ModeCharDevice != 0)}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "contracts" {
			vm.Contracts = *contracts
		}
	})
	switch {
	case *strict && (flags.NArg() != 1 || *test || *explain || *emitGo):
		flags.Usage()
		os.Exit(64)
	case *explain:
		trailingJSON := flags.NArg() == 2 && (flags.Arg(1) == "-json" || flags.Arg(1) == "--json")
		if (!trailingJSON && flags.NArg() != 1) || *check || *lint || *test || *emitGo || *trace || *debug {
			flags.Usage()
			os.Exit(64)
		}
		os.Exit(explainFile(&vm, flags.Arg(0), *asJSON || trailingJSON))
	case *asJSON:
		flags.Usage()
		os.Exit(64)
	case *emitGo && (flags.NArg() != 1 || flags.NFlag() != 1):
		flags.Usage()
		os.Exit(64)
	case *check && (*test || flags.NArg() != 1):
		flags.Usage()
		os.Exit(64)
	case *test && flags.NArg() == 1:
		os.Exit(runTests(flags.Arg(0), vm))
	case *test:
		flags.Usage()
		os.Exit(64)
	}
	switch flags.NArg() {
	case 0:
		repl(&vm)
	case 1:
		runFile(&vm, flags.Arg(0), *lint, *check, *emitGo)
	default:
		flags.Usage()
		os.Exit(64)
	}
}

func explainFile(vm *VM, path string, asJSON bool) int {
	line := 0
	if i := strings.LastIndexByte(path, ':'); i > 0 {
		if n, err := strconv.Atoi(path[i+1:]); err == nil {
			if n < 1 {
				fmt.Fprintln(os.Stderr, "Expected a positive line number.")
				return 64
			}
			path, line = path[:i], n
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read file %q: %v\n", path, err)
		return 74
	}
	vm.sourcePath = path
	var chunk Chunk
	source := string(data)
	analysis := newMutationAnalysis()
	if !compileSource(source, &chunk, vm, nil, nil, analysis) {
		return 65
	}
	entries := analysis.explanations(chunk.source)
	if line != 0 {
		selected := entries[:0]
		for _, e := range entries {
			if e.Location.Line == line {
				selected = append(selected, e)
			}
		}
		entries = selected
	}
	if asJSON {
		report := struct {
			SchemaVersion int           `json:"schemaVersion"`
			Entries       []explanation `json:"entries"`
		}{1, entries}
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 74
		}
		return 0
	}
	if len(entries) == 0 {
		fmt.Println("No calls or functions here.")
	}
	for _, e := range entries {
		fmt.Printf("%s:%d:%d  %s\n", path, e.Location.Line, e.Location.Column, e.Expression)
		positions, action := e.Declared, "Requires"
		if len(e.Granted) != 0 {
			positions, action = e.Granted, "Grants"
		}
		for _, slot := range positions {
			if slot == 0 {
				fmt.Printf("  %s mut for the receiver.\n", action)
			} else {
				fmt.Printf("  %s mut for argument %d.\n", action, slot)
			}
		}
		if len(e.Effects) == 0 {
			fmt.Println("  No mutation detected.")
		}
		for _, effect := range e.Effects {
			if effect.Kind == "unknown" {
				fmt.Printf("  Unknown effects: %s", effect.Reason)
			} else {
				fmt.Printf("  May modify %s%s", effect.Target, strings.TrimSuffix(effect.Path, "[]"))
			}
			fmt.Printf(" (%s:%d:%d)\n", effect.Origin.File, effect.Origin.Line, effect.Origin.Column)
		}
	}
	return 0
}

func repl(vm *VM) {
	reader := bufio.NewReader(os.Stdin)
	for submission := 1; ; submission++ {
		fmt.Print("> ")
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			fmt.Fprintln(os.Stderr, "Could not read input:", err)
			os.Exit(74)
		}
		vm.sourcePath = fmt.Sprintf("<repl:%d>", submission)
		if len(line) > 0 && vm.Interpret(line) == InterpretRuntimeError {
			vm.reportRuntimeError()
		}
		if err == io.EOF {
			fmt.Println()
			return
		}
	}
}

func runFile(vm *VM, path string, lintEnabled, check, emitGo bool) {
	vm.sourcePath = path
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read file %q: %v\n", path, err)
		os.Exit(74)
	}
	var lint *globalLint
	if lintEnabled {
		lint = &globalLint{declarations: make(map[string]struct{})}
	}
	if check {
		if !vm.checkSource(string(source), lint) {
			os.Exit(65)
		}
		return
	}
	if emitGo {
		var chunk Chunk
		if !compile(string(source), &chunk, vm, nil) {
			os.Exit(65)
		}
		program, err := emitGoSource(&chunk)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: -emit-go: %v\n", path, err)
			os.Exit(65)
		}
		if _, err := os.Stdout.Write(program); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(74)
		}
		return
	}
	result := vm.interpretSource(string(source), lint)
	lint.flushSummary(os.Stderr)
	switch result {
	case InterpretCompileError:
		os.Exit(65)
	case InterpretRuntimeError:
		vm.reportRuntimeError()
		os.Exit(70)
	}
}

// runTests runs each "/// assert" comment line as a test, the way Rust runs
// doc tests. Before each test, a new VM defines only the file's top-level
// fun, class, exception and const declarations, so tests cannot affect each other.
// It returns the exit code: 0 all passed, 1 a test failed, 65 or 70 when the
// file itself fails to compile or to set up.
func runTests(path string, options VM) int {
	source, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Could not read file %q: %v\n", path, err)
		return 74
	}
	return runDocTests(string(source), path, options)
}
