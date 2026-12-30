// Package compiler translates asm2 source into a standalone Go program.
package compiler

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/scanner"
)

// An Error points at the original asm2 input.
type Error struct {
	File         string
	Line, Column int
	Message      string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Line, e.Column, e.Message)
}

type value struct{ code, typ string }
type compiler struct {
	lexeme
	project   *project
	exprDepth int
	tokens    []lexeme
	cursor    int
	start     scanner.Position
	*scope
	functions       map[string]signature
	calls           []callSite
	goPackages      *goImports
	enums           map[string]map[string]string
	structs         map[string]map[string]string
	genericStructs  map[string]typeRegisters
	specializations map[string]structInstance
	defs            []string
	typeDefs        []string
	defPos          []scanner.Position
	prints          bool
	files           bool
	words           bool
	defaultInk      bool
}

// Compile returns formatted Go source or the first source diagnostic.
func Compile(filename, source string) ([]byte, error) {
	return CompileWithLoader(filename, source, os.ReadFile)
}

// CompileWithLoader resolves relative imports through readFile. Editors can
// supply an in-memory snapshot that includes unsaved files.
func CompileWithLoader(filename, source string, readFile func(string) ([]byte, error)) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*Error); ok {
				out, err = nil, e
			} else {
				panic(r)
			}
		}
	}()
	c := &compiler{
		scope: newScope(), genericStructs: map[string]typeRegisters{}, specializations: map[string]structInstance{}, functions: map[string]signature{}, goPackages: &goImports{},
		enums: map[string]map[string]string{}, structs: map[string]map[string]string{},
	}
	c.project = projectTokens(filename, source, readFile)
	c.tokens = c.project.output
	if dir := filepath.Dir(filename); dir != "." {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			c.goPackages.dir = dir
		}
	}
	c.next()
	c.block(false)
	c.finishScope()
	c.checkCalls()
	return c.generate()
}

func (c *compiler) block(inFunction bool) {
	for c.kind != scanner.EOF {
		if !inFunction && c.kind == fileBoundary {
			c.next()
			continue
		}
		if inFunction && c.tok == ")" {
			return
		}
		c.start = c.pos
		op, kind := c.tok, c.kind
		c.next()
		if kind == inlineGo {
			c.inline(op, inFunction)
			continue
		}
		if kind == scanner.Ident && c.take(":") {
			c.label(op)
			continue
		}
		if inFunction && (op == "fn" || op == "enum" || op == "construction" || op == "alias") {
			fail(c.start, "definitions must be at top level")
		}
		// A dot after cmp or print can introduce an atom.
		implicit := op != "match" && op != "cmp" && op != "print" && op != "say" && op != "ifparse"
		if kind == scanner.Ident && c.tok == "." && (implicit || c.goPackages.paths[op] != "") {
			var code string
			if c.symbols[op] != "" {
				c.expect(".")
				code, _ = c.method(c.baseRef(op, c.start), c.ident())
			} else {
				code, _ = c.goInvocation(c.goMember(op))
			}
			c.expect(";")
			c.emit(code)
			continue
		}
		switch op {
		case "match":
			c.matchBlock()
		case "collect", "fold":
			c.collect(op == "fold")
		case "repeat":
			c.repeatBlock()
		case "reject":
			c.reject()
		case "embed":
			fail(c.start, "embed requires literal asm2 source")
		case "token":
			c.customToken()
		case "ifparse":
			c.ifParse()
		case "then_do":
			fail(c.start, "then_do must follow ifparse")
		case "parse":
			if c.symbols["ifparse"] == "" && c.take("ifparse") {
				c.expect(",")
				c.ifParse()
			} else {
				c.fileOp(op)
			}
		case "alias":
			c.packageAlias()
		case "fn":
			c.function(false)
		case "closure":
			c.function(true)
		case "call":
			c.call()
		case "call_from_go":
			c.goCall()
		case "push":
			if c.result == "" {
				fail(c.start, "push ret requires a function with a result")
			}
			c.expect("ret")
			c.expect(",")
			v := c.expr()
			if v.typ == "int" && (c.result == "rune" || c.result == "byte") {
				v = value{c.result + "(" + v.code + ")", c.result}
			}
			if v.typ != c.result {
				fail(c.start, "return type is %s, got %s", c.result, v.typ)
			}
			c.expect(";")
			c.emit("asmRet = " + v.code)
			c.pushed = true
		case "ret":
			c.expect(";")
			c.emit("return")
		case "jmp":
			c.emit("goto " + c.target())
		case "cmp":
			c.compare()
		case "je", "jne", "jl", "jle", "jg", "jge":
			fail(c.start, "%s must follow cmp or another conditional jump", op)

		case "var", "const":
			if c.take("(") {
				for !c.take(")") {
					c.start = c.pos
					c.declare(op)
				}
				c.take(";")
			} else {
				c.declare(op)
			}
		case "construction", "enum":
			c.definition(op)
		case "print", "say":
			c.say()
		case "mov", "add", "sub", "mul", "div", "mod":
			c.assignment(op)
		default:
			if _, ok := fileOps[op]; ok || op == "try" {
				c.fileOp(op)
			} else {
				fail(c.start, "unknown instruction %q", op)
			}
		}
	}
}

var arithmetic = map[string]string{"add": "+", "sub": "-", "mul": "*", "div": "/", "mod": "%"}

func (c *compiler) assignment(op string) {
	dest := c.reference()
	source := func() string {
		c.expect(",")
		v := c.expr()
		if dest.typ != v.typ {
			fail(c.start, "%s requires matching types, got %s and %s", op, dest.typ, v.typ)
		}
		return v.code
	}
	left := source()
	operator := arithmetic[op]
	if op != "mov" && c.tok == "," {
		right := source()
		c.emit(dest.code + " = " + left + " " + operator + " " + right)
	} else {
		c.emit(dest.code + " " + operator + "= " + left)
	}
	c.expect(";")
}

func fail(p scanner.Position, f string, args ...any) {
	panic(&Error{p.Filename, p.Line, p.Column, fmt.Sprintf(f, args...)})
}
func (c *compiler) next() {
	if c.cursor >= len(c.tokens) {
		c.kind = scanner.EOF
		c.tok = ""
		return
	}
	c.lexeme = c.tokens[c.cursor]
	c.cursor++
}

func (c *lexer) scan() {
	for {
		c.kind = c.s.Scan()
		c.pos = c.s.Position
		t := c.s.TokenText()
		if t == `""` && c.s.Peek() == '"' {
			c.inlineBody()
			return
		}
		if t == "—" || (t == "-" && c.tok == ";" && c.s.Peek() == ' ') {
			for r := c.s.Next(); r != '\n' && r != scanner.EOF; r = c.s.Next() {
			}
			continue
		}
		if t == "“" {
			var b strings.Builder
			for r := c.s.Next(); r != '”'; r = c.s.Next() {
				if r == scanner.EOF || r == '\n' {
					fail(c.pos, "unterminated string")
				}
				b.WriteRune(r)
			}
			t = strconv.Quote(b.String())
			c.kind = scanner.String
		}
		c.tok = t
		return
	}
}
func (c *compiler) take(s string) bool {
	if c.tok != s {
		return false
	}
	c.next()
	return true
}
func (c *compiler) expect(s string) {
	if !c.take(s) {
		fail(c.pos, "expected %q, got %q", s, c.tok)
	}
}
func (c *compiler) ident() string {
	if c.kind != scanner.Ident {
		fail(c.pos, "expected identifier, got %q", c.tok)
	}
	n := c.tok
	c.next()
	return n
}

// Reserve the asm prefix for generated names and escape Go predeclared names.
func name(n string) string {
	if n == "_" || n == "main" || n == "init" || n == "fmt" || strings.HasPrefix(n, "asm") || token.IsKeyword(n) || types.Universe.Lookup(n) != nil {
		return "asm_" + n
	}
	return n
}

var primitives = map[string]string{"Document": "asmDocument", "Integer": "int", "Float": "float64", "String": "string", "Bool": "bool", "Atom": "asmAtom"}

func (c *compiler) fresh() string {
	p := c.pos
	n := c.ident()
	if n == "TRUE" || n == "FALSE" || primitives[n] != "" || c.goPackages.paths[n] != "" || c.symbols[n] != "" || c.enums[n] != nil || c.structs[name(n)] != nil {
		fail(p, "reserved or already declared name %q", n)
	}
	return n
}
func (c *compiler) emit(s string) { c.body = append(c.body, s); c.bodyPos = append(c.bodyPos, c.start) }
func (c *compiler) declare(op string) {
	if op == "var" && c.take("[") {
		c.goResults()
		return
	}
	// The initializer still sees the parameter when a local shadows it.
	var n string
	if c.params[c.tok] != "" {
		n = c.ident()
	} else {
		n = c.fresh()
	}
	c.expect(",")
	var v value
	if op == "var" && c.symbols["nil"] == "" && c.take("nil") {
		v = value{"nil", "error"}
	} else if op == "var" && c.tok == "call_from_go" && c.symbols[c.tok] == "" {
		c.next()
		v = c.goValue(c.goTarget())
	} else {
		v = c.expr()
	}
	c.expect(";")
	delete(c.params, n)
	c.symbols[n] = v.typ
	c.emit(op + " " + name(n) + " " + v.typ + " = " + v.code)
	if op == "var" {
		c.locals = append(c.locals, local{len(c.body) - 1, "var " + name(n) + " " + v.typ, name(n) + " = " + v.code})
		c.emit("_ = " + name(n))
	}
}

func (c *compiler) fieldType() string {
	if c.take("%") {
		n := c.ident()
		id := "asmType_" + n
		if c.types.bounds[id] == "" {
			fail(c.start, "unknown type register %%%s", n)
		}
		return id
	}
	if c.take("[") {
		if c.take("]") {
			return "[]" + c.fieldType()
		}
		if c.kind != scanner.Int {
			fail(c.pos, "expected array length")
		}
		size := c.tok
		c.next()
		c.expect("]")
		return "[" + size + "]" + c.fieldType()
	}
	p := c.pos
	pointer := c.take("*")
	n := c.ident()
	if c.tok == "." || pointer {
		path, member := c.goMember(n)
		obj, ok := c.goObject(path, member).(*types.TypeName)
		if !ok || !obj.Exported() {
			fail(p, "unknown exported Go type %s.%s", path, member)
		}
		t := obj.Type()
		if pointer {
			t = types.NewPointer(t)
		}
		return c.goTypeName(t)
	}
	if t := primitives[n]; t != "" {
		if t == "asmDocument" {
			c.files = true
		}
		return t
	}
	if c.structs[name(n)] != nil {
		return c.constructionType(n)
	}
	if c.enums[n] != nil {
		return name(n)
	}
	if n == "rune" || n == "byte" || n == "error" {
		return n
	}
	if t := shortTypes[n]; t != "" {
		return t
	}
	fail(p, "unknown type %q", n)
	return ""
}
func (c *compiler) definition(op string) {
	n := c.fresh()
	typ := name(n)
	typeDecl := ""
	if op == "construction" {
		outer := c.types
		defer func() { c.types = outer }()
		c.types, typeDecl = c.registers()
		c.genericStructs[typ] = c.types
	}
	c.expect("(")
	var lines []string
	if op == "enum" {
		members := map[string]string{}
		lines = append(lines, "type "+typ+" string")
		for !c.take(")") {
			p := c.pos
			m := c.ident()
			c.expect(";")
			if members[m] != "" {
				fail(p, "duplicate member %q", m)
			}
			id := fmt.Sprintf("asmEnum%d", len(c.defs)+len(lines))
			members[m] = id
			lines = append(lines, "const "+id+" "+typ+" = "+strconv.Quote(m))
		}
		if len(members) == 0 {
			fail(c.start, "empty enum")
		}
		c.enums[n] = members
	} else {
		schema := map[string]string{}
		lines = append(lines, "type "+typ+typeDecl+" struct {")
		for !c.take(")") {
			field := c.ident()
			c.expect(",")
			t := c.fieldType()
			schema[field] = t
			c.expect(";")
			lines = append(lines, name(field)+" "+t)
		}
		lines = append(lines, "}")
		c.structs[typ] = schema
	}
	c.take(";")
	c.typeDefs = append(c.typeDefs, lines...)
	for _, line := range lines {
		c.defs = append(c.defs, line)
		c.defPos = append(c.defPos, c.start)
	}
}

func (c *compiler) expr() value {
	c.exprDepth++
	if c.exprDepth > 128 {
		fail(c.pos, "expression nesting limit exceeded")
	}
	v := c.primary()
	for {
		switch {
		case c.take("."):
			member := c.ident()
			if field := c.structs[v.typ][member]; field != "" {
				v = value{v.code + "." + name(member), field}
			} else {
				v = c.singleResult(c.method(v, member))
			}
		case c.take("["):
			v = c.indexValue(v)
		default:
			c.exprDepth--
			return v
		}
	}
}

func (c *compiler) primary() value {
	p := c.pos
	if c.take("@") {
		return c.callback(c.ident(), p)
	}
	if c.take(".") {
		return value{"asmAtom(" + strconv.Quote(c.ident()) + ")", "asmAtom"}
	}
	if c.take("[") {
		first := c.expr()
		items := []string{first.code}
		for c.take(",") {
			v := c.expr()
			if v.typ != first.typ {
				fail(p, "array elements must have the same type")
			}
			items = append(items, v.code)
		}
		c.expect("]")
		typ := fmt.Sprintf("[%d]%s", len(items), first.typ)
		return value{typ + "{" + strings.Join(items, ",") + "}", typ}
	}
	sign := ""
	if c.take("-") {
		sign = "-"
	}
	t := c.tok
	switch c.kind {
	case scanner.Int:
		c.next()
		return value{sign + t, "int"}
	case scanner.Float:
		c.next()
		return value{sign + t, "float64"}
	}
	if sign != "" {
		if c.kind == scanner.Ident {
			v := c.expr()
			if v.typ != "int" && v.typ != "float64" && c.types.bounds[v.typ] == "" {
				fail(p, "expected number after '-'")
			}
			return value{"(-" + v.code + ")", v.typ}
		}
		fail(p, "expected number after '-'")
	}
	switch c.kind {
	case scanner.String, scanner.RawString:
		c.next()
		s, err := strconv.Unquote(t)
		if err != nil {
			fail(p, "invalid string")
		}
		return value{strconv.Quote(s), "string"}
	case scanner.Ident:
		if t == "TRUE" || t == "FALSE" {
			c.next()
			return value{strings.ToLower(t), "bool"}
		}
		if t == "call" && c.symbols[t] == "" {
			c.next()
			return c.functionValue(c.ident(), p)
		}
		_, closure := c.closures[t]
		if c.cursor < len(c.tokens) && (c.symbols[t] == "" || closure) && c.structs[name(t)] == nil {
			next := c.tokens[c.cursor].tok
			if next == "(" {
				c.next()
				if operator(t) != "" || t == "not" || t == "len" || t == "float" {
					return c.operation(t, c.arguments(), p)
				}
				if c.project.macros[t].keyword {
					return c.keywordValue(t, c.arguments(), p)
				}
				return c.functionValue(t, p)
			}
			if next == "[" {
				c.next()
				return c.functionValue(t, p)
			}
		}
		if t == "Document" {
			c.files = true
			c.next()
			c.expect("{")
			c.expect("}")
			return value{"asmDocument{root:map[string]any{}}", "asmDocument"}
		}
		if members := c.enums[t]; members != nil {
			c.next()
			c.expect(".")
			m := c.ident()
			if members[m] == "" {
				fail(p, "unknown member %s.%s", t, m)
			}
			return value{members[m], name(t)}
		}
		if c.structs[name(t)] != nil {
			c.next()
			typ := c.constructionType(t)
			schema := c.structs[typ]
			c.expect("{")
			var fields []string
			if !c.take("}") {
				for {
					f := c.ident()
					c.expect(":")
					v := c.expr()
					if schema[f] != v.typ {
						fail(p, "invalid field or type for %s.%s", t, f)
					}
					fields = append(fields, name(f)+":"+v.code)
					if !c.take(",") {
						break
					}
				}
				c.expect("}")
			}
			return value{typ + "{" + strings.Join(fields, ",") + "}", typ}
		}
		if c.symbols[t] == "" {
			c.next()
			if c.tok == "." {
				return c.goValue(c.goMember(t))
			}
			fail(p, "unknown variable or constant %q", t)
		}
		v, m := c.refOrMethod(c.ident(), p)
		if m != "" {
			return c.singleResult(c.method(v, m))
		}
		return v
	}
	fail(p, "expected value, got %q", t)
	return value{}
}
func (c *compiler) reference() value {
	p := c.pos
	v, m := c.refOrMethod(c.ident(), p)
	if m != "" {
		fail(p, "a method cannot be a destination")
	}
	return v
}
func (c *compiler) baseRef(n string, p scanner.Position) value {
	typ := c.symbols[n]
	if typ == "" {
		fail(p, "unknown variable or constant %q", n)
	}
	code := name(n)
	if c.params[n] != "" {
		code = c.params[n]
	}
	return value{code, typ}
}

func (c *compiler) refOrMethod(n string, p scanner.Position) (value, string) {
	v := c.baseRef(n, p)
	typ, code := v.typ, v.code
	for {
		p = c.pos
		switch {
		case c.take("."):
			field := c.ident()
			if c.tok == "(" && c.structs[typ][field] == "" {
				return value{code, typ}, field
			}
			if c.structs[typ][field] == "" {
				fail(p, "unknown field %q on %s", field, typ)
			}
			typ = c.structs[typ][field]
			code += "." + name(field)
		case c.take("["):
			v = c.indexValue(value{code, typ})
			typ, code = v.typ, v.code
		default:
			return value{code, typ}, ""
		}
	}
}

func (c *compiler) indexValue(v value) value {
	typ, code := v.typ, v.code
	p := c.pos
	if !strings.HasPrefix(typ, "[") {
		fail(p, "expected array, got %s", typ)
	}
	index := c.expr()
	if index.typ != "int" {
		fail(p, "array index must be an integer")
	}
	c.expect("]")
	if t := c.goPackages.known[typ]; t != nil {
		switch seq := t.Underlying().(type) {
		case *types.Slice:
			typ = c.goTypeName(seq.Elem())
		case *types.Array:
			typ = c.goTypeName(seq.Elem())
		}
	} else {
		typ = typ[strings.IndexByte(typ, ']')+1:]
	}
	code += "[" + index.code + "]"
	return value{code, typ}
}

// Check the generated statements before formatting so diagnostics can be
// mapped back to asm2. A local print signature avoids loading Go packages.
func (c *compiler) generate() ([]byte, error) {
	lines := []string{"package main"}
	lines = append(lines, c.goPackages.lines...)
	// Type-check calls with runtime signatures, as for print. Insert the
	// standalone implementation only after mapping user diagnostics.
	runtime := "type asmAtom string"
	if c.files {
		runtime += "; type asmDocument struct{ root any; _ [0]func() }; func asmFile(string,any,...any)error{return nil};func asmMust(error){};func asmReport(){}"
	}
	if c.defaultInk {
		runtime += "; func asmInkParse(asmDocument)asmDocument{panic(0)};func asmInkCheck(asmDocument)asmDocument{panic(0)}"
	}
	if c.words {
		runtime += "; func asmCustomToken(string,any,string,int,int,int)asmDocument{return asmDocument{}};" +
			"func asmLex(*asmDocument,string,...any)error{return nil};" +
			"func asmReject(asmDocument,string){};func asmAnalyze(*asmDocument,asmDocument,...func(asmDocument)asmDocument)error{return nil};" +
			"func asmTokenize(*asmDocument,string,...string)error{return nil};" +
			"func asmMatches(any,bool,int,*int,...any)bool{return false}"
	}
	lines = append(lines, runtime, "func asmPrint(...any) {}")
	stub := len(lines) - 1
	positions := make([]scanner.Position, len(lines))
	lines = append(lines, c.defs...)
	positions = append(positions, c.defPos...)
	mainHeader := "func main(){"
	if c.files {
		mainHeader += "defer asmReport();"
	}
	lines = append(lines, mainHeader)
	positions = append(positions, c.start)
	lines = append(lines, c.body...)
	positions = append(positions, c.bodyPos...)
	lines = append(lines, "}")
	src := strings.Join(lines, "\n")
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "generated.go", src, 0)
	if err != nil {
		return nil, err
	}
	// A nested Go result may have a type from a third package. Only keep
	// that import if the generated code actually names the type.
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	config := types.Config{Importer: c.goPackages.loader, DisableUnusedImportCheck: true}
	if _, err := config.Check("main", fs, []*ast.File{file}, info); err != nil {
		if e, ok := err.(types.Error); ok {
			// A keyword used as a value may generate a multiline function literal.
			i := 0
			line := fs.Position(e.Pos).Line
			for i < len(lines) {
				line -= 1 + strings.Count(lines[i], "\n")
				if line <= 0 {
					break
				}
				i++
			}
			if i >= 0 && i < len(positions) {
				fail(positions[i], "%s", e.Msg)
			}
		}
		return nil, err
	}
	used := map[string]bool{}
	for _, obj := range info.Uses {
		if pkg, ok := obj.(*types.PkgName); ok {
			used[pkg.Name()] = true
		}
	}
	printer := c.goPackages.aliases["fmt"]
	for i, imp := range file.Imports {
		if imp.Name.Name != "_" && imp.Name.Name != "." && !used[imp.Name.Name] && !(c.prints && imp.Name.Name == printer) {
			lines[i+1] = ""
		}
	}
	lines[stub] = ""
	if c.files {
		_, lines[stub-1], _ = strings.Cut(aonSource, "package compiler")
		if c.words {
			lines[stub-1] = withWordRuntime(lines[stub-1])
			if c.defaultInk {
				lines[stub-1] = withAnalysisRuntime(lines[stub-1])
			}
		}
	}
	if c.prints {
		if printer == "" {
			printer = "fmt"
			lines[0] += "\nimport \"fmt\""
		}
		lines[stub] = "func asmPrint(values ...any) { " + printer + ".Println(values...) }"
	}
	return format.Source([]byte(strings.Join(lines, "\n")))
}
