package main

// Like require and ensure, keep defer(x) available as an ordinary call.
func (p *parser) startsDefer() bool {
	if p.current.Type != TokenIdentifier || p.current.Lexeme != "defer" {
		return false
	}
	look := p.scanner.lookahead()
	next := look.ScanToken()
	return next.Type == TokenIdentifier || next.Type == TokenThis || next.Type == TokenLeftParen && next.start > p.current.end
}

func (p *parser) deferStatement() {
	if p.function == nil {
		p.ruleError(p.previous, "Can't defer a call outside a function.")
	}
	// Only the outermost call ending at the semicolon consumes deferStart.
	// Receivers, indexes and argument expressions execute immediately.
	p.deferStart = p.current.start
	p.parsePrecedence(precCall)
	if p.deferStart != 0 && !p.panicMode {
		p.errorAt(p.current, "Expect a call followed by ';' after 'defer'.")
	}
	p.deferStart = 0
	p.consume(TokenSemicolon, "Expect ';' after deferred call.")
}

type deferredCall struct {
	owner  int // Frame depth at registration.
	site   int
	values []Value // Callee followed by evaluated arguments.
}

// The newest registration is eligible only when its frame exits. During
// unwinding, keep is the depth of the next handler, including its owner.
func nextDeferred(count, owner, keep int) int {
	if count == 0 || owner <= keep {
		return -1
	}
	return count - 1
}

func (vm *VM) pendingDefer(keep int) int {
	n := len(vm.deferred)
	if n == 0 {
		return -1
	}
	return nextDeferred(n, vm.deferred[n-1].owner, keep)
}

// Transfer roots to the operand stack and remove the registration before
// dispatch: even an immediate call error must not retry this cleanup.
func (vm *VM) callDeferred(i int) string {
	c := vm.deferred[i]
	vm.deferred[i] = deferredCall{}
	vm.deferred = vm.deferred[:i]
	frame := &vm.frames[c.owner-1]
	frame.deferSite = c.site
	slot := vm.StackTop
	for _, v := range c.values {
		vm.push(v)
	}
	vm.failureKind = "TypeError"
	message := vm.callValue(c.values[0], len(c.values)-1, slot)
	if len(vm.frames) == c.owner && message == "" {
		// A native call or class without an initializer finished inline.
		vm.drop()
		frame.deferSite = 0
	}
	return message
}
