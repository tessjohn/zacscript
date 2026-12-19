# Zacscript grammar

**This is the complete syntax that the compiler accepts.** It uses the notation of [Crafting Interpreters' Lox grammar](https://craftinginterpreters.com/appendix-i.html), so the two can be read side by side. The [language guide](language-specification.md) says what each construct means, and the [conformance suite](../testdata/conformance/README.md) checks both.

A program that parses can still be rejected. The grammar describes shape. [Rules the grammar cannot express](#rules-the-grammar-cannot-express) lists the compile errors that depend on context, such as `break` outside a loop, and type errors are described in the guide's [Types](language-specification.md#types) section.

## Notation

A rule is `name → body ;`. Quoted text is literal, `UPPERCASE` names are tokens from the [lexical grammar](#lexical-grammar), `|` separates alternatives, `*` repeats zero or more times, `+` one or more times, `?` makes an item optional, and parentheses group.

## Syntactic grammar

### Programs

```ebnf
program        → expression EOF
               | declaration* EOF ;
```

A file or REPL line that is exactly one expression with no final `;` prints its value. Every other program is a sequence of declarations.

### Declarations

```ebnf
declaration    → classDecl
               | exceptionDecl
               | familyDecl
               | funDecl
               | varDecl
               | constDecl
               | statement ;

classDecl      → "class" IDENTIFIER "{" member* "}" ;
exceptionDecl  → "exception" IDENTIFIER ( ";" | "{" member* "}" ) ;
familyDecl     → "exception" "family" IDENTIFIER "{" exceptionList "}" ;
member         → delegateDecl | "mut"? IDENTIFIER function ;
delegateDecl   → "delegate" IDENTIFIER ":" IDENTIFIER
                 ( "(" IDENTIFIER ( "," IDENTIFIER )* ")" )? ";" ;

funDecl        → "fun" IDENTIFIER function ;
function       → "(" parameters? ")" ( ":" type )? "{" contract* declaration* "}" ;
parameters     → parameter ( "," parameter )* ;
parameter      → "mut"? IDENTIFIER ( ":" type )? ;
contract       → ( "require" | "ensure" ) expression ";" ;

varDecl        → "var" IDENTIFIER ( ":" type )? ( "=" expression )? ";" ;
constDecl      → "const" IDENTIFIER "=" expression ";" ;

type           → ( "fun" | "[" type "]" | IDENTIFIER ) "?"? ;
```

There is no superclass clause. A class names its parts with `delegate` instead. In a `type`, the identifiers `num`, `str`, `bool`, `map` and `list` name built-in types, and any other identifier names a class. A trailing `?` also allows `nil`.

### Statements

```ebnf
statement      → exprStmt
               | printStmt
               | assertStmt
               | block
               | ifStmt
               | switchStmt
               | whileStmt
               | forStmt
               | forInStmt
               | breakStmt
               | nextStmt
               | returnStmt
               | deferStmt
               | beginStmt
               | retryStmt
               | raiseStmt
               | useStmt ;

exprStmt       → expression ";" ;
printStmt      → "print" expression ";" ;
assertStmt     → "assert" expression ( "," STRING )? ";" ;
block          → "{" declaration* "}" ;

ifStmt         → "if" "(" expression ")" statement ( "else" statement )? ;
switchStmt     → "switch" "(" expression ")" "{"
                 ( "case" expression ":" statement* )*
                 ( "default" ":" statement* )? "}" ;
whileStmt      → "while" "(" expression ")" statement ;
forStmt        → "for" "(" ( varDecl | exprStmt | ";" )
                 expression? ";" expression? ")" statement ;
forInStmt      → "for" "(" "var" IDENTIFIER "in" expression ")" statement ;
breakStmt      → "break" ";" ;
nextStmt       → "next" ";" ;
returnStmt     → "return" expression? ";" ;
deferStmt      → "defer" call ";" ;

beginStmt      → "begin" block rescueClause+ ;
rescueClause   → "rescue" exceptionList? ( "(" IDENTIFIER ")" )?
                 "{" ( "ignore" ";" | declaration* ) "}" ;
exceptionList  → IDENTIFIER ( "," IDENTIFIER )* ;
retryStmt      → "retry" ( "(" NUMBER ")" )? ";" ;
raiseStmt      → "raise" expression? ";" ;
useStmt        → "use" expression ( "as" IDENTIFIER )? "{" declaration* "}" ;
```

An `else` belongs to the nearest `if`. An expression statement cannot start with `{`, which opens a block, or with `fun`, which starts a function declaration. Wrap an anonymous function in parentheses to use it there. A `case` or `default` body holds statements, not declarations, so put a `var` inside braces. A `case` runs only its own statements, with no fallthrough. A `rescue` without exception names catches everything. An `assert` message is a plain string literal and cannot contain `${...}`. The `call` after `defer` must end with an argument list, such as `defer pop(xs);` or `defer this.close();`.

### Expressions

```ebnf
expression     → assignment ;

assignment     → ( call "." IDENTIFIER | call "[" expression "]" | IDENTIFIER )
                 assignOp assignment
               | conditional ;
assignOp       → "=" | "+=" | "-=" | "*=" | "/=" | "%=" ;

conditional    → logic_or ( "?" assignment ":" conditional )? ;
logic_or       → logic_and ( "or" logic_and )* ;
logic_and      → equality ( "and" equality )* ;
equality       → comparison ( ( "!=" | "==" ) comparison )* ;
comparison     → term ( ( ">" | ">=" | "<" | "<=" ) term )* ;
term           → factor ( ( "-" | "+" ) factor )* ;
factor         → unary ( ( "/" | "*" | "%" ) unary )* ;
unary          → ( "!" | "-" ) unary | power ;
power          → call ( "**" unary )? ;

call           → "mut"? primary ( "(" arguments? ")"
                         | "." IDENTIFIER
                         | "[" ( expression | slice ) "]" )* ;
arguments      → argument ( "," argument )* ;
argument       → "mut"? expression ;
slice          → expression? ":" expression? ;

primary        → "true" | "false" | "nil" | "this"
               | NUMBER | STRING | IDENTIFIER
               | "(" expression ")"
               | list
               | lambda ;
list           → "[" ( expression ( "," expression )* ","? )? "]" ;
lambda         → "fun" function
               | IDENTIFIER "=>" expression
               | "(" ( arrowParam ( "," arrowParam )* )? ")" "=>" expression ;
arrowParam     → "mut"? IDENTIFIER ;
```

`mut` is contextual. It can precede a parameter or method name (except `init`), or an argument or receiver starting with an identifier or `this`. In `f(mut)`, `f(mut[i])` and `f(mut())`, `mut` remains an ordinary name. A receiver prefix requires a call and applies to the first call in the chain. At the start of an argument, `mut` marks that argument. Use `f((mut x.take()))` to mark the inner receiver instead. See [mutation permissions](language-specification.md#mutation-permissions).

A lambda's body extends as far right as possible, as in JavaScript. Arrow parameters have no types and an arrow body is one expression. A `fun` lambda takes the full `function` form, including types and contracts. Lists allow a trailing comma, and argument and parameter lists do not.

### Operator precedence

From lowest to highest. Zacscript implements this table directly as a Pratt parser in [compiler.go](../compiler.go), and the rules above express the same order.

| Level | Operators | Grouping |
|---|---|---|
| Assignment | `=` `+=` `-=` `*=` `/=` `%=` | Right |
| Conditional | `? :` | Right |
| Or | `or` | Left |
| And | `and` | Left |
| Equality | `==` `!=` | Left |
| Comparison | `<` `<=` `>` `>=` | Left |
| Term | `+` `-` | Left |
| Factor | `*` `/` `%` | Left |
| Unary | `!` `-` | Right |
| Power | `**` | Right |
| Call | `()` `.` `[]` | Left |

Power binds tighter than a unary operator on its left, so `-2 ** 2` is `-4`. A unary operator on its right is allowed, so `2 ** -1` is `0.5`.

## Lexical grammar

```ebnf
NUMBER         → DIGIT+ ( "." DIGIT+ )? ;
IDENTIFIER     → ALPHA ( ALPHA | DIGIT )* ;
STRING         → '"' ( CHARACTER | ESCAPE | "${" expression "}" )* '"' ;
ESCAPE         → "\" ( "\" | '"' | "n" | "r" | "t" | "${" ) ;
ALPHA          → "a" ... "z" | "A" ... "Z" | "_" ;
DIGIT          → "0" ... "9" ;
```

`CHARACTER` is any character other than `"` that does not start `${`, including a line break. A backslash before any other character keeps both characters. Interpolated expressions nest, including strings inside them. `-5` is the unary operator applied to `5`, and there are no exponent, hexadecimal or separator forms.

Whitespace separates tokens and is otherwise ignored. `//` starts a comment that runs to the end of the line. A `///` comment line that contains an `assert` statement is also a test that `-test` runs, and other `///` lines are documentation. `/*` starts a block comment that the first `*/` ends, so block comments do not nest. A `#!` line is ignored only as the very first line of a file or REPL input, and `#` anywhere else is an error.

**Reserved words** cannot be identifiers:

`and` `assert` `begin` `break` `case` `class` `const` `default` `delegate` `else` `exception` `false` `for` `fun` `if` `ignore` `in` `next` `nil` `or` `print` `raise` `rescue` `retry` `return` `switch` `this` `true` `use` `var` `while`

Lox reserves `super`. Zacscript has no inheritance, so `super` is an ordinary name for a variable, parameter, field, method or function. Zacscript reserves `next`, so a linked-list field cannot use that name.

**Contextual words** are ordinary identifiers except in one position:

| Word | Special only |
|---|---|
| `family` | Right after `exception`, when another identifier follows |
| `as` | After the manager expression in `use` |
| `defer` | At the start of a statement, followed by an identifier, `this`, or `(` after a space, so `defer(x);` is a call |
| `require`, `ensure` | At the start of a function body, followed by a condition. Before `(`, `[` or `-` a space is required, so `require (x > 0);` is a contract and `require(x);` is a call |
| `old(...)`, `result` | Inside an `ensure` condition |
| `init` | As a method name, where it is the initializer |
| `num`, `str`, `bool`, `map`, `list` | In a type |

## Rules the grammar cannot express

The compiler also rejects these programs, which parse. Each is a compile error with exit status 65.

- **Placement:** `return` outside a function, and `return` with a value in `init`. `this` outside a class body. `break` and `next` outside a loop in the same function. `retry` and a bare `raise;` outside a rescue in the same function. `defer` outside a function. `exception` and `exception family` declarations below top level. Contracts anywhere but the start of a function body, `require` after `ensure`, and `result` or `old()` outside `ensure`.
- **Names:** a local read in its own initializer, a local declared twice in one block, and an assignment to a `const`. A `const` must also be declared before any code uses its name. A closure can only capture a local that is never reassigned, and it cannot assign to it ([ADR 0025](adr/0025-read-only-closures.md)).
- **Exceptions:** a rescue body cannot be empty. `ignore;` must stand alone in a rescue that names concrete exceptions, not a family. A rescue cannot follow a catch-all or repeat a filter. Filters must name declared exceptions or families, and `raise` takes an exception instance. A `retry` count is a positive integer literal no larger than 16,777,215.
- **Classes:** a delegate field must be unique and a delegate list cannot name `init`. A class with delegates must define `init`. A class cannot delegate to itself, and it cannot list a method it defines.
- **Constants and contracts:** a `const` initializer cannot call, create a function or list, read a variable, access a field or interpolate. A contract can read only parameters, `this`, constants, `len()` and `has()`, and it cannot assign.
- **Types:** see [Types](language-specification.md#types). For example, `var x = 1; x = "s";` and `f("hi")` for a `num` parameter are compile errors.
- **Limits:** 255 parameters, 255 arguments and 255 list-literal items. Bytecode limits are in [Implementation limits](language-specification.md#implementation-limits).
