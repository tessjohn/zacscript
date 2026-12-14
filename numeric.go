package main

// fuseNumeric handles GET_LOCAL followed by a short numeric load and an
// operator. A miss leaves the stack and IP untouched for ordinary dispatch.
func (vm *VM) fuseNumeric(base, slot int) bool {
	code := vm.Chunk.Code[vm.IP:]
	if len(code) < 3 {
		return false
	}
	op := code[2]
	if !(OpAdd <= op && op <= OpDivide || OpLess <= op && op <= OpGreaterEqual) {
		return false
	}
	index := int(code[1])
	var right *Value
	switch code[0] {
	case OpConstant:
		if index >= len(vm.Chunk.Constants.Values) {
			return false
		}
		right = &vm.Chunk.Constants.Values[index]
	case OpGetLocal:
		if base+index >= vm.StackTop {
			return false
		}
		right = &vm.Stack[base+index]
	default:
		return false
	}
	if right.kind != numberKind {
		return false
	}
	result := vm.Stack[slot]
	numericOperation(op, &result, right.number)
	vm.IP += 3
	if len(code) >= 6 && code[3] == OpSetLocal && code[5] == OpPop && base+int(code[4]) < vm.StackTop {
		vm.Stack[base+int(code[4])] = result
		vm.IP += 3
	} else {
		vm.push(result)
	}
	return true
}

// compileLoop accepts a comparison and straight-line local assignments only.
// The parser supplies the condition, increment and exit offsets. Keeping the
// bytecode intact lets tracing and nonnumeric calls use the ordinary VM.
func (c *Chunk) compileLoop(start, increment, exit int) {
	end := len(c.Code)
	if exit != start+6 || end < start+13 || c.Code[end-4] != OpLoop {
		return
	}
	condition := c.Code[start : exit-1]
	if condition[4] < OpLess || condition[4] > OpGreaterEqual {
		return
	}
	// Every read and destination must be numeric on entry. No accepted
	// instruction can subsequently change a type, allocate or throw.
	var slots []byte
	operand := func(code []byte) func([]Value) float64 {
		i := code[1]
		switch code[0] {
		case OpGetLocal:
			slots = append(slots, i)
			return func(locals []Value) float64 { return locals[i].number }
		case OpConstant:
			if int(i) < len(c.Constants.Values) && c.Constants.Values[i].kind == numberKind {
				n := c.Constants.Values[i].number
				return func([]Value) float64 { return n }
			}
		}
		return nil
	}
	left, right := operand(condition), operand(condition[2:])
	if left == nil || right == nil {
		return
	}
	var steps []func([]Value)
	assignments := func(code []byte) bool {
		for len(code) > 0 {
			if len(code) < 8 || code[4] < OpAdd || code[4] > OpDivide || code[5] != OpSetLocal || code[7] != OpPop {
				return false
			}
			a, b := operand(code), operand(code[2:])
			if a == nil || b == nil {
				return false
			}
			op, dest := code[4], code[6]
			slots = append(slots, dest)
			steps = append(steps, func(locals []Value) {
				x, y := a(locals), b(locals)
				locals[dest].number = x
				numericOperation(op, &locals[dest], y)
			})
			code = code[8:]
		}
		return true
	}
	body := exit + 3 // Skip the conditional jump operands and POP.
	if increment != start {
		// A for loop jumps over the increment on its first iteration.
		distance, ok := c.readOperand(body+1, 2)
		if !ok || distance < 3 || increment+distance > end-4 {
			return
		}
		body = increment + distance
		if !assignments(c.Code[body:end-4]) || !assignments(c.Code[increment:body-3]) {
			return
		}
	} else if !assignments(c.Code[body : end-4]) {
		return
	}
	if len(steps) == 0 {
		return
	}
	if c.loops == nil {
		c.loops = make(map[int]func([]Value) int)
	}
	compare := condition[4]
	c.loops[start] = func(locals []Value) int {
		for _, i := range slots {
			if int(i) >= len(locals) || locals[i].kind != numberKind {
				return start
			}
		}
		for {
			v := NumberValue(left(locals))
			numericOperation(compare, &v, right(locals))
			if !v.boolean {
				return end
			}
			for _, step := range steps {
				step(locals)
			}
		}
	}
}
