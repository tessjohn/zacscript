package main

// Only the block form is invalid. Calls and bindings named try are legal.
func (p *parser) startsTryBlock() bool {
	if p.current.Type != TokenIdentifier || p.current.Lexeme != "try" {
		return false
	}
	look := p.scanner.lookahead()
	return look.ScanToken().Type == TokenLeftBrace
}

// A keyword typo is still a legal identifier. Only consider it after an
// expression statement fails, and only in a compatible statement shape.
func (p *parser) keywordHint(at Token) string {
	start := p.statementStart
	if start.Type != TokenIdentifier || at.Type == TokenError || at.start <= start.start || p.definedGlobals[start.Lexeme] {
		return ""
	}
	if id, ok := p.vm.globals.ids[start.Lexeme]; ok && p.vm.globals.bindings[id].defined {
		return ""
	}
	if _, ok := p.resolveConstant(start); ok {
		return ""
	}
	for fn := p.functionCompiler; fn != nil; fn = fn.enclosing {
		for _, l := range fn.locals {
			if l.name == start.Lexeme {
				return ""
			}
		}
	}
	var words []string
	switch {
	case p.previous == start && at.Type == TokenLeftBrace:
		words = []string{"begin"}
	case p.previous == start && (at.Type == TokenIdentifier || at.Type == TokenNumber || at.Type == TokenString || at.Type == TokenStringStart || at.Type == TokenTrue || at.Type == TokenFalse || at.Type == TokenNil || at.Type == TokenThis):
		words = []string{"print", "assert", "raise", "use"}
		if p.function != nil && !p.initializer {
			words = append(words, "return")
		}
		if at.Type == TokenIdentifier {
			words = append(words, "var", "const", "fun", "class")
			if p.scopeDepth == 0 {
				words = append(words, "exception")
			}
		}
	case at.Type == TokenLeftBrace && p.previous.Type == TokenRightParen:
		words = []string{"if", "while", "switch"}
	case at.Type == TokenSemicolon || at.Type == TokenVar || at.Type == TokenIn:
		words = []string{"for"}
	default:
		return ""
	}
	if p.previous != start {
		s := NewScanner(p.scanner.Source[start.end:])
		if s.ScanToken().Type != TokenLeftParen {
			return ""
		}
	}
	choices := make(map[string]struct{}, len(words))
	for _, word := range words {
		choices[word] = struct{}{}
	}
	choice := closestName(start.Lexeme, choices)
	if choice == "" {
		for _, word := range words {
			if oneKeywordEdit(start.Lexeme, word) {
				if choice != "" {
					return ""
				}
				choice = word
			}
		}
	}
	if choice == "" {
		return ""
	}
	return "Did you mean '" + choice + "'?"
}

// Restricted Damerau–Levenshtein at distance one needs only the first
// mismatch: the suffix must agree after a single edit or adjacent swap.
func oneKeywordEdit(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	for len(a) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	if len(a) < len(b) {
		return a == b[1:]
	}
	return len(a) > 0 && a[1:] == b[1:] || len(a) > 1 && a[0] == b[1] && a[1] == b[0] && a[2:] == b[2:]
}
