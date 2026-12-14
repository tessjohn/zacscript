# Guarded execution

**Status** Implemented in the VM. Compiling to [standalone Go](../aot.md) is experimental and opt-in.

Keep one bytecode format for the compiler, interpreter, tracing and disassembler. Speed up operations only when the VM can check their assumptions before skipping work. A different argument type, field layout or execution mode must never change the result of a program.

## Calls and fields reuse storage

Direct function calls enter a frame without the recursive forwarding machinery. Keep arity, parameter checks, frame limits and typed returns. The compiler already omits parameter metadata for entirely untyped signatures. Results replace the callee in place. During exceptional cleanup, discard the release result and resume the saved exception as required by ADR 0019.

Store the first two field names and values inside each instance. This avoids allocating eight table entries for a small object. It costs extra space for empty instances. A property read remembers a slot number, never a receiver or a value. Check the name at that slot every time, since fields can shadow methods, move after deletion or appear in different orders. Overflow uses the existing table. Both collectors traverse both stores. A class-wide history of layouts would also have to manage the lifetime of dynamic field names.

## Concatenation keeps canonical strings

Continue interning every result so that equal strings have the same identity under both collectors (ADRs 0004 and 0005). Resume FNV-1a from the left operand's hash and process only the suffix. Repeated appends still copy the growing prefix, so total copying remains quadratic. Table growth and collector compaction both use powers of two, allowing a mask for probing. Numeric keys use the SplitMix64 finalizer with both signs of zero mapped to zero.

## Numeric shortcuts preserve the original instructions

The [VM](../../numeric.go) can combine two numeric loads, a binary operation and an optional assignment. On a failed guard it resumes ordinary dispatch without consuming the lookahead. Tracing always runs the original instructions.

For simple `while` and `for` loops, the compiler also prepares Go closures for a comparison and a sequence of arithmetic assignments. At the first jump back to the condition, check that each local read or written holds a number. The accepted operations cannot allocate, call user code or change types, so the check holds for the remaining iterations. Other loops stay on bytecode. These internal Go closures do not add lexical closures to Zacscript.

The Go emitter is a separate experiment. It translates supported bytecode to Go control flow and rejects unsupported operations before writing output. Keep the VM as the default because the emitter does not cover the full language or provide the same diagnostics. See [measurements](../performance.md) and [scope](../aot.md).
