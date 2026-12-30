// Embedded only for programs that use staticly_analyze.
package compiler

import (
	asmCheckFmt "fmt"
	asmCheckConv "strconv"
	asmCheckScan "text/scanner"
)

// BEGIN ANALYSIS RUNTIME
type asmSourceToken struct {
	text, kind, value, file string
	line, col               int
}
type asmBinding struct {
	typ  string
	slot int
}
type asmRoutine struct {
	args          []string
	result        string
	entry, locals int
}
type asmAnalyzer struct {
	tokens            []asmSourceToken
	pos, slots, depth int
	scopes            []map[string]asmBinding
	functions         map[string]*asmRoutine
	current           *asmRoutine
	code              []any
	calls             []map[string]any
}

func asmAnalyze(dst *asmDocument, stream asmDocument) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if d, ok := r.(*asmParseError); ok {
				err = d
			} else {
				panic(r)
			}
		}
	}()
	a := asmAnalyzer{functions: map[string]*asmRoutine{}, code: []any{}}
	rows, ok := stream.root.([]any)
	if !ok || len(rows) == 0 {
		return asmCheckFmt.Errorf("expected a lex token stream")
	}
	for i, row := range rows {
		m, _ := row.(map[string]any)
		text, _ := m["text"].(string)
		kind, _ := m["kind"].(asmAtom)
		file, _ := m["file"].(string)
		line, _ := m["line"].(int)
		col, _ := m["column"].(int)
		if kind == "" || line < 1 || col < 1 || (kind == "eof") != (i == len(rows)-1) || text == "" && kind != "eof" {
			return asmCheckFmt.Errorf("invalid token at index %d", i)
		}
		// A custom token can give a keyword a new spelling.
		switch kind {
		case "let", "say", "fn", "if", "else", "while", "repeat", "return", "true", "false":
			text = string(kind)
		default:
			if base, ok := m["base"].(asmAtom); ok {
				kind = base
			}
		}
		a.tokens = append(a.tokens, asmSourceToken{text, string(kind), asmCheckFmt.Sprint(m["value"]), file, line, col})
	}
	a.compile()
	dst.root = map[string]any{"code": a.code, "locals": a.slots}
	return nil
}

func (t asmSourceToken) bad(format string, args ...any) {
	panic(&asmParseError{asmCheckScan.Position{Filename: t.file, Line: t.line, Column: t.col}, asmCheckFmt.Sprintf(format, args...)})
}
func (a *asmAnalyzer) peek() asmSourceToken { return a.tokens[a.pos] }
func (a *asmAnalyzer) next() asmSourceToken {
	t := a.peek()
	if t.kind == "eof" {
		t.bad("unexpected end of input")
	}
	a.pos++
	return t
}
func (a *asmAnalyzer) take(text string) bool {
	if a.peek().text != text {
		return false
	}
	a.next()
	return true
}
func (a *asmAnalyzer) expect(text string) {
	if !a.take(text) {
		a.peek().bad("expected %q, got %q", text, a.peek().text)
	}
}
func (a *asmAnalyzer) name() asmSourceToken {
	t := a.next()
	if t.kind != "word" {
		t.bad("expected a name")
	}
	switch t.text {
	case "let", "say", "if", "else", "fn", "return", "while", "repeat", "true", "false":
		t.bad("reserved name %q", t.text)
	}
	return t
}
func (a *asmAnalyzer) typeName() string {
	t := a.next()
	switch t.text {
	case "int", "float", "string", "bool":
		return t.text
	}
	t.bad("unknown type %q", t.text)
	return ""
}
func (a *asmAnalyzer) scope() { a.scopes = append(a.scopes, map[string]asmBinding{}) }
func (a *asmAnalyzer) declare(t asmSourceToken, typ string) int {
	scope := a.scopes[len(a.scopes)-1]
	if _, ok := scope[t.text]; ok {
		t.bad("duplicate variable %q", t.text)
	}
	scope[t.text] = asmBinding{typ, a.slots}
	a.slots++
	return a.slots - 1
}
func (a *asmAnalyzer) lookup(t asmSourceToken) asmBinding {
	for i := len(a.scopes) - 1; i >= 0; i-- {
		if v, ok := a.scopes[i][t.text]; ok {
			return v
		}
	}
	t.bad("undefined variable %q", t.text)
	return asmBinding{}
}
func (a *asmAnalyzer) emit(t asmSourceToken, op string, n int) map[string]any {
	ins := map[string]any{"op": op, "n": n, "line": t.line, "column": t.col, "file": t.file}
	a.code = append(a.code, ins)
	return ins
}
func asmRequire(t asmSourceToken, want, got string) {
	if want != got {
		t.bad("expected %s, got %s", want, got)
	}
}
func (a *asmAnalyzer) header() (asmSourceToken, []asmSourceToken, *asmRoutine) {
	name := a.name()
	a.expect("(")
	var params []asmSourceToken
	f := new(asmRoutine)
	if !a.take(")") {
		for {
			params = append(params, a.name())
			a.expect(":")
			f.args = append(f.args, a.typeName())
			if a.take(")") {
				break
			}
			a.expect(",")
		}
	}
	a.expect("->")
	f.result = a.typeName()
	return name, params, f
}

// Collect signatures first. Forward calls and mutual recursion use the
// same checks as ordinary calls, even inside never-executed code.
func (a *asmAnalyzer) compile() {
	depth := 0
	for a.peek().kind != "eof" {
		t := a.next()
		switch t.text {
		case "{":
			depth++
		case "}":
			depth--
			if depth < 0 {
				t.bad("unexpected }")
			}
		case "fn":
			if depth != 0 {
				t.bad("functions must be top level")
			}
			name, _, sig := a.header()
			if a.functions[name.text] != nil {
				name.bad("duplicate function %q", name.text)
			}
			a.functions[name.text] = sig
		}
	}
	a.pos = 0
	a.scope()
	for a.peek().kind != "eof" {
		if !a.take("fn") {
			a.statement()
			continue
		}
		name, params, _ := a.header()
		f := a.functions[name.text]
		skip := a.emit(name, "jump", 0)
		f.entry = len(a.code)
		outer, slots := a.scopes, a.slots
		a.scopes = nil
		a.slots = 0
		a.scope()
		a.current = f
		for i, p := range params {
			a.declare(p, f.args[i])
		}
		if !a.block() {
			name.bad("function %q may finish without returning %s", name.text, f.result)
		}
		f.locals = a.slots
		a.scopes, a.slots, a.current = outer, slots, nil
		skip["n"] = len(a.code)
	}
	a.emit(a.peek(), "end", 0)
	for _, ins := range a.calls {
		f := a.functions[ins["name"].(string)]
		ins["n"] = f.entry
		ins["argc"] = len(f.args)
		ins["locals"] = f.locals
	}
}

func (a *asmAnalyzer) block() bool {
	a.expect("{")
	a.scope()
	returned := false
	for !a.take("}") {
		if returned {
			a.peek().bad("unreachable statement")
		}
		returned = a.statement()
	}
	a.scopes = a.scopes[:len(a.scopes)-1]
	return returned
}
func (a *asmAnalyzer) statement() bool {
	a.depth++
	defer func() { a.depth-- }()
	if a.depth > 512 {
		a.peek().bad("nesting limit exceeded")
	}
	t := a.next()
	switch t.text {
	case "let":
		name := a.name()
		typ := ""
		if a.take(":") {
			typ = a.typeName()
		}
		a.expect("=")
		actual := a.expr(1)
		if typ != "" {
			asmRequire(name, typ, actual)
		}
		a.emit(t, "store", a.declare(name, actual))
	case "say":
		typ := a.expr(1)
		a.emit(t, "say", 0)["type"] = typ
	case "return":
		if a.current == nil {
			t.bad("return outside function")
		}
		asmRequire(t, a.current.result, a.expr(1))
		a.expect(";")
		a.emit(t, "ret", 0)
		return true
	case "if":
		asmRequire(t, "bool", a.expr(1))
		branch := a.emit(t, "zero", 0)
		yes := a.block()
		if !a.take("else") {
			branch["n"] = len(a.code)
			return false
		}
		end := a.emit(t, "jump", 0)
		branch["n"] = len(a.code)
		var no bool
		if a.peek().text == "if" {
			no = a.statement()
		} else {
			no = a.block()
		}
		end["n"] = len(a.code)
		return yes && no
	case "while":
		start := len(a.code)
		asmRequire(t, "bool", a.expr(1))
		exit := a.emit(t, "zero", 0)
		a.block()
		a.emit(t, "jump", start)
		exit["n"] = len(a.code)
		return false
	case "repeat":
		asmRequire(t, "int", a.expr(1))
		counter := a.slots
		a.slots++
		a.emit(t, "store", counter)
		start := len(a.code)
		a.emit(t, "load", counter)
		a.emit(t, "int", 0)
		a.emit(t, ">", 0)["type"] = "int"
		exit := a.emit(t, "zero", 0)
		if a.take("->") {
			typ := a.expr(1)
			a.emit(t, "say", 0)["type"] = typ
			a.expect(";")
		} else {
			a.block()
		}
		a.emit(t, "load", counter)
		a.emit(t, "int", 1)
		a.emit(t, "-", 0)["type"] = "int"
		a.emit(t, "store", counter)
		a.emit(t, "jump", start)
		exit["n"] = len(a.code)
		return false
	default:
		if t.kind != "word" {
			t.bad("expected statement, got %q", t.text)
		}
		if a.take("(") {
			a.invoke(t)
			a.emit(t, "drop", 0)
		} else {
			v := a.lookup(t)
			a.expect("=")
			asmRequire(t, v.typ, a.expr(1))
			a.emit(t, "store", v.slot)
		}
	}
	a.expect(";")
	return false
}
func (a *asmAnalyzer) invoke(t asmSourceToken) string {
	f := a.functions[t.text]
	if f == nil {
		t.bad("unknown function %q", t.text)
	}
	n := 0
	if !a.take(")") {
		for {
			if n >= len(f.args) {
				t.bad("%s expects %d arguments", t.text, len(f.args))
			}
			asmRequire(a.peek(), f.args[n], a.expr(1))
			n++
			if a.take(")") {
				break
			}
			a.expect(",")
		}
	}
	if n != len(f.args) {
		t.bad("%s expects %d arguments", t.text, len(f.args))
	}
	ins := a.emit(t, "call", 0)
	ins["name"] = t.text
	a.calls = append(a.calls, ins)
	return f.result
}

var asmPrecedence = map[string]int{
	"||": 1, "&&": 2,
	"==": 3, "!=": 3,
	"<": 4, ">": 4, "<=": 4, ">=": 4,
	"+": 5, "-": 5,
	"*": 6, "/": 6, "%": 6,
}

func (a *asmAnalyzer) expr(min int) string {
	a.depth++
	defer func() { a.depth-- }()
	if a.depth > 512 {
		a.peek().bad("expression nesting limit exceeded")
	}
	t := a.next()
	typ := ""
	switch t.text {
	case "(":
		typ = a.expr(1)
		a.expect(")")
	case "-", "!":
		typ = a.expr(7)
		if t.text == "!" {
			asmRequire(t, "bool", typ)
		} else if typ != "int" && typ != "float" {
			t.bad("expected numeric operand")
		}
		a.emit(t, "unary", 0)["type"] = typ
	case "true", "false":
		typ = "bool"
		n := 0
		if t.text == "true" {
			n = 1
		}
		a.emit(t, "int", n)
	default:
		switch t.kind {
		case "word":
			if a.take("(") {
				typ = a.invoke(t)
			} else {
				v := a.lookup(t)
				typ = v.typ
				a.emit(t, "load", v.slot)
			}
		case "integer":
			n, e := asmCheckConv.ParseInt(t.text, 0, asmCheckConv.IntSize)
			if e != nil {
				t.bad("invalid integer")
			}
			typ = "int"
			a.emit(t, typ, int(n))
		case "float":
			x, e := asmCheckConv.ParseFloat(t.text, 64)
			if e != nil {
				t.bad("invalid float")
			}
			typ = "float"
			a.emit(t, typ, 0)["value"] = x
		case "string":
			typ = "string"
			a.emit(t, typ, 0)["value"] = t.value
		default:
			t.bad("expected expression, got %q", t.text)
		}
	}
	for asmPrecedence[a.peek().text] >= min {
		op := a.next()
		// Both sides are checked. At runtime the first operand can skip the second.
		if op.text == "&&" || op.text == "||" {
			asmRequire(op, "bool", typ)
			short := a.emit(op, "zero", 0)
			if op.text == "||" {
				a.emit(op, "int", 1)
				end := a.emit(op, "jump", 0)
				short["n"] = len(a.code)
				asmRequire(op, "bool", a.expr(asmPrecedence[op.text]+1))
				end["n"] = len(a.code)
			} else {
				asmRequire(op, "bool", a.expr(asmPrecedence[op.text]+1))
				end := a.emit(op, "jump", 0)
				short["n"] = len(a.code)
				a.emit(op, "int", 0)
				end["n"] = len(a.code)
			}
			continue
		}
		rhs := a.expr(asmPrecedence[op.text] + 1)
		asmRequire(op, typ, rhs)
		a.emit(op, op.text, 0)["type"] = typ
		switch op.text {
		case "==", "!=":
			typ = "bool"
		case "<", "<=", ">", ">=":
			if typ == "bool" {
				op.bad("cannot order bool values")
			}
			typ = "bool"
		case "%":
			asmRequire(op, "int", typ)
		default:
			if typ != "int" && typ != "float" && !(typ == "string" && op.text == "+") {
				op.bad("invalid %s operator for %s", op.text, typ)
			}
		}
	}
	return typ
}
