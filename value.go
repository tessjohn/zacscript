package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

type valueKind uint8

const (
	nilKind         valueKind = 0
	numberKind      valueKind = 1
	boolKind        valueKind = 2
	stringKind      valueKind = 3
	classKind       valueKind = 4
	instanceKind    valueKind = 5
	nativeKind      valueKind = 6
	functionKind    valueKind = 7
	boundMethodKind valueKind = 8
	hashMapKind     valueKind = 9
	listKind        valueKind = 10
)

type nativeFunction uint8

const (
	hasFieldNative     nativeFunction = 0
	deleteNative       nativeFunction = 1
	clockNative        nativeFunction = 2
	hashMapNative      nativeFunction = 3
	hasNative          nativeFunction = 4
	lenNative          nativeFunction = 5
	pushNative         nativeFunction = 6
	popNative          nativeFunction = 7
	insertNative       nativeFunction = 8
	removeNative       nativeFunction = 9
	strNative          nativeFunction = 10
	isMapNative        nativeFunction = 11
	sortedNative       nativeFunction = 12
	duplicateKeyNative nativeFunction = 13
)

// Value carries the runtime type alongside its data. The zero value is nil.
type Value struct {
	ref     any // Only *Obj pointers; scalars stay inline.
	number  float64
	kind    valueKind
	boolean bool
	native  nativeFunction
}

// Probing for a different object type returns nil, as the separate fields did.
func (v Value) asString() *ObjString           { p, _ := v.ref.(*ObjString); return p }
func (v Value) asClass() *ObjClass             { p, _ := v.ref.(*ObjClass); return p }
func (v Value) asInstance() *ObjInstance       { p, _ := v.ref.(*ObjInstance); return p }
func (v Value) asFunction() *ObjFunction       { p, _ := v.ref.(*ObjFunction); return p }
func (v Value) asBoundMethod() *ObjBoundMethod { p, _ := v.ref.(*ObjBoundMethod); return p }
func (v Value) asHashMap() *ObjHashMap         { p, _ := v.ref.(*ObjHashMap); return p }
func (v Value) asList() *ObjList               { p, _ := v.ref.(*ObjList); return p }

// A closure reads either a parent local or a capture forwarded by its parent.
type captureSource struct {
	slot      int
	forwarded bool
}

type ObjFunction struct {
	sources     []captureSource
	captures    []Value
	arity       int
	chunk       Chunk
	name        *ObjString
	initializer bool
	mutable     []int       // Receiver in slot zero, parameters in slots 1..arity.
	params      []typedName // Checked on entry; untyped parameters are unknown.
	result      staticType  // Checked on return.
}

// Go reclaims classes and methods; Zacscript traces their reachable strings.
type ObjClass struct {
	exception      bool
	shortException bool
	name           *ObjString
	methods        Table
	delegates      []classDelegate
	resolutions    map[string]methodResolution
}

// Go owns instances and their field-table storage, including unreachable cycles.
// Zacscript's string collector traces fields to preserve interned identities.
type ObjInstance struct {
	failure *exceptionInfo
	class   *ObjClass
	fields  instanceFields
}

// A method value preserves its original receiver even if stored on another
// instance. It is not a closure and does not capture enclosing local variables.
type ObjBoundMethod struct {
	receiver *ObjInstance
	method   *ObjFunction
	// Forwarders retain the outer receiver and resolve its current part on call.
	forwardName string
}

// HashMaps reuse Table without treating its tombstones as live entries.
// Go owns storage; Zacscript traces keys and values for its string collector.
// ObjList is an ordered, growable list (ADR 0013). A typed list keeps its
// item type, and every store into it is checked against that type.
type ObjList struct {
	items []Value
	item  staticType
}

// index converts a list index. With allowEnd, len(list) is also valid, for
// insert. Negative and fractional indexes are errors (ADR 0013).
func (l *ObjList) index(key Value, allowEnd bool) (int, string) {
	if key.kind != numberKind || key.number != math.Trunc(key.number) {
		return 0, "List index must be a whole number."
	}
	limit := len(l.items)
	if allowEnd {
		limit++
	}
	if key.number < 0 || key.number >= float64(limit) {
		return 0, fmt.Sprintf("List index %g is out of range for a list of length %d.", key.number, len(l.items))
	}
	return int(key.number), ""
}

type ObjHashMap struct {
	entries Table
	size    int
}

// Keep pending keys in a hidden list traced by both collectors. A bucket
// cursor would miss or repeat keys if the body resized the table.
func (m *ObjHashMap) nextKey(cursor *Value) (Value, bool) {
	if cursor.kind == numberKind {
		keys := make([]Value, 0, m.size)
		for i := range m.entries.entries {
			entry := &m.entries.entries[i]
			if entry.state == bucketOccupied {
				keys = append(keys, entry.key)
			}
		}
		*cursor = Value{kind: listKind, ref: &ObjList{items: keys}}
	}
	pending := cursor.asList()
	for len(pending.items) > 0 {
		last := len(pending.items) - 1
		key := pending.items[last]
		pending.items[last] = Value{}
		pending.items = pending.items[:last]
		if _, present := m.entries.Get(key); present {
			return key, true
		}
	}
	return Value{}, false
}

func (key Value) mapKeyError() string {
	switch key.kind {
	case nilKind, boolKind, stringKind:
		return ""
	case numberKind:
		if math.IsNaN(key.number) {
			return "NaN cannot be used as a map key."
		}
		return ""
	default:
		return "Map keys must be strings, numbers, booleans, or nil."
	}
}

func (m *ObjHashMap) get(key Value) (Value, string) {
	if message := key.mapKeyError(); message != "" {
		return Value{}, message
	}
	value, found := m.entries.Get(key)
	if !found {
		return Value{}, "Undefined map key."
	}
	return value, ""
}

func NumberValue(number float64) Value {
	return Value{kind: numberKind, number: number}
}

func BoolValue(boolean bool) Value {
	return Value{kind: boolKind, boolean: boolean}
}

func StringValue(text string) Value {
	return internedStringValue(&ObjString{text: text, hash: hashString(text)})
}

func internedStringValue(object *ObjString) Value {
	return Value{kind: stringKind, ref: object}
}

// ClassValue creates a distinct class, even if another class has the same name.
func ClassValue(name *ObjString) Value {
	return Value{kind: classKind, ref: &ObjClass{name: name}}
}

func (v Value) isFalsey() bool {
	return v.kind == nilKind || (v.kind == boolKind && !v.boolean)
}

type ValueArray struct {
	Values []Value
}

func (a *ValueArray) Write(value Value) {
	a.Values = append(a.Values, value)
}

func PrintValue(value Value) {
	writeValue(os.Stdout, value, 'g', nil)
}

func valueText(value Value) string {
	if value.kind == stringKind {
		return value.asString().text
	}
	var text strings.Builder
	writeValue(&text, value, 'f', nil)
	return text.String()
}

func writeValue(out io.Writer, value Value, numberFormat byte, open []*ObjList) {
	switch value.kind {
	case nilKind:
		fmt.Fprint(out, "nil")
	case numberKind:
		fmt.Fprint(out, strconv.FormatFloat(value.number, numberFormat, -1, 64))
	case boolKind:
		fmt.Fprint(out, value.boolean)
	case stringKind:
		if len(open) > 0 {
			fmt.Fprintf(out, "%q", value.asString().text)
		} else {
			fmt.Fprint(out, value.asString().text)
		}
	case classKind:
		fmt.Fprint(out, value.asClass().name.text)
	case instanceKind:
		fmt.Fprint(out, value.asInstance().class.name.text, " instance")
	case functionKind, boundMethodKind:
		function := value.asFunction()
		if value.kind == boundMethodKind {
			if value.asBoundMethod().forwardName != "" {
				fmt.Fprintf(out, "<fn %s>", value.asBoundMethod().forwardName)
				return
			}
			function = value.asBoundMethod().method
		}
		if function == nil || function.name == nil {
			fmt.Fprint(out, "<script>")
		} else {
			fmt.Fprintf(out, "<fn %s>", function.name.text)
		}
	case nativeKind:
		fmt.Fprint(out, "<native fn>")
	case hashMapKind:
		// Do not recursively print entries: maps can contain themselves.
		fmt.Fprint(out, "<HashMap>")
	case listKind:
		list := value.asList()
		for _, outer := range open {
			if outer == list {
				fmt.Fprint(out, "[...]")
				return
			}
		}
		open = append(open, list)
		fmt.Fprint(out, "[")
		for i, item := range list.items {
			if i > 0 {
				fmt.Fprint(out, ", ")
			}
			writeValue(out, item, numberFormat, open)
		}
		fmt.Fprint(out, "]")
	}
}

// valuesEqual is ==: lists compare items in order, everything else as before.
// A pair of lists already being compared counts as equal only if identical,
// so comparing lists that contain themselves ends.
func valuesEqual(a, b Value, open [][2]*ObjList) bool {
	if a.kind != listKind || b.kind != listKind {
		return a == b
	}
	if a.asList() == b.asList() {
		return true
	}
	if len(a.asList().items) != len(b.asList().items) {
		return false
	}
	for _, pair := range open {
		if pair == [2]*ObjList{a.asList(), b.asList()} {
			return false
		}
	}
	open = append(open, [2]*ObjList{a.asList(), b.asList()})
	for i := range a.asList().items {
		if !valuesEqual(a.asList().items[i], b.asList().items[i], open) {
			return false
		}
	}
	return true
}
