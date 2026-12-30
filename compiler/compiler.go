// Package compiler translates asm2 source into a standalone Go program.
package compiler

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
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
	s               scanner.Scanner
	kind            rune
	tok             string
	pos, start      scanner.Position
	symbols         map[string]string
	enums           map[string]map[string]string
	structs         map[string]map[string]string
	defs, body      []string
	defPos, bodyPos []scanner.Position
	prints          bool
}

// Compile returns formatted Go source or the first source diagnostic.
func Compile(filename, source string) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*Error); ok {
				out, err = nil, e
			} else {
				panic(r)
			}
		}
	}()
	c := &compiler{symbols: map[string]string{}, enums: map[string]map[string]string{}, structs: map[string]map[string]string{}}
	c.s.Init(strings.NewReader(source))
	c.s.Filename = filename
	c.s.Mode = scanner.GoTokens &^ scanner.ScanChars
	c.s.Error = func(s *scanner.Scanner, msg string) { fail(s.Pos(), "%s", msg) }
	c.next()
	for c.kind != scanner.EOF {
		c.start = c.pos
		op := c.tok
		c.next()
		switch op {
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
		case "print":
			c.prints = true
			args := []string{c.expr().code}
			for c.take(",") {
				args = append(args, c.expr().code)
			}
			c.expect(";")
			c.emit("asmPrint(" + strings.Join(args, ",") + ")")
		case "mov", "add", "sub", "mul", "div":
			dest := c.reference()
			c.expect(",")
			rhs := c.expr()
			if dest.typ != rhs.typ {
				fail(c.start, "%s requires matching types, got %s and %s", op, dest.typ, rhs.typ)
			}
			c.expect(";")
			operator := map[string]string{"mov": "=", "add": "+=", "sub": "-=", "mul": "*=", "div": "/="}[op]
			c.emit(dest.code + " " + operator + " " + rhs.code)
		default:
			fail(c.start, "unknown instruction %q", op)
		}
	}
	return c.generate()
}

func fail(p scanner.Position, f string, args ...any) {
	panic(&Error{p.Filename, p.Line, p.Column, fmt.Sprintf(f, args...)})
}
func (c *compiler) next() {
	for {
		c.kind = c.s.Scan()
		c.pos = c.s.Position
		t := c.s.TokenText()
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

var primitives = map[string]string{"Integer": "int", "Float": "float64", "String": "string", "Bool": "bool", "Atom": "asmAtom"}

func (c *compiler) fresh() string {
	p := c.pos
	n := c.ident()
	if n == "TRUE" || n == "FALSE" || primitives[n] != "" || c.symbols[n] != "" || c.enums[n] != nil || c.structs[name(n)] != nil {
		fail(p, "reserved or already declared name %q", n)
	}
	return n
}
func (c *compiler) emit(s string) { c.body = append(c.body, s); c.bodyPos = append(c.bodyPos, c.start) }
func (c *compiler) declare(op string) {
	n := c.fresh()
	c.expect(",")
	v := c.expr()
	c.expect(";")
	c.symbols[n] = v.typ
	c.emit(op + " " + name(n) + " " + v.typ + " = " + v.code)
	if op == "var" {
		c.emit("_ = " + name(n))
	}
}

func (c *compiler) fieldType() string {
	if c.take("[") {
		if c.kind != scanner.Int {
			fail(c.pos, "expected array length")
		}
		size := c.tok
		c.next()
		c.expect("]")
		return "[" + size + "]" + c.fieldType()
	}
	p := c.pos
	n := c.ident()
	if t := primitives[n]; t != "" {
		return t
	}
	if c.structs[name(n)] != nil || c.enums[n] != nil {
		return name(n)
	}
	fail(p, "unknown type %q", n)
	return ""
}
func (c *compiler) definition(op string) {
	n := c.fresh()
	typ := name(n)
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
		lines = append(lines, "type "+typ+" struct {")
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
	for _, line := range lines {
		c.defs = append(c.defs, line)
		c.defPos = append(c.defPos, c.start)
	}
}

func (c *compiler) expr() value {
	p := c.pos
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
		if members := c.enums[t]; members != nil {
			c.next()
			c.expect(".")
			m := c.ident()
			if members[m] == "" {
				fail(p, "unknown member %s.%s", t, m)
			}
			return value{members[m], name(t)}
		}
		if schema := c.structs[name(t)]; schema != nil {
			c.next()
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
			return value{name(t) + "{" + strings.Join(fields, ",") + "}", name(t)}
		}
		return c.reference()
	}
	fail(p, "expected value, got %q", t)
	return value{}
}
func (c *compiler) reference() value {
	p := c.pos
	n := c.ident()
	typ := c.symbols[n]
	if typ == "" {
		fail(p, "unknown variable or constant %q", n)
	}
	code := name(n)
	for {
		p = c.pos
		switch {
		case c.take("."):
			field := c.ident()
			if c.structs[typ][field] == "" {
				fail(p, "unknown field %q on %s", field, typ)
			}
			typ = c.structs[typ][field]
			code += "." + name(field)
		case c.take("["):
			if !strings.HasPrefix(typ, "[") {
				fail(p, "expected array, got %s", typ)
			}
			index := c.expr()
			if index.typ != "int" {
				fail(p, "array index must be an integer")
			}
			c.expect("]")
			typ = typ[strings.IndexByte(typ, ']')+1:]
			code += "[" + index.code + "]"
		default:
			return value{code, typ}
		}
	}
}

// Check the generated statements before formatting so diagnostics can be
// mapped back to asm2. A local print signature avoids loading Go packages.
func (c *compiler) generate() ([]byte, error) {
	lines := []string{"package main", "type asmAtom string", "func asmPrint(...any) {}"}
	positions := make([]scanner.Position, len(lines))
	lines = append(lines, c.defs...)
	positions = append(positions, c.defPos...)
	lines = append(lines, "func main(){")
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
	if _, err := new(types.Config).Check("main", fs, []*ast.File{file}, nil); err != nil {
		if e, ok := err.(types.Error); ok {
			i := fs.Position(e.Pos).Line - 1
			if i >= 0 && i < len(positions) {
				fail(positions[i], "%s", e.Msg)
			}
		}
		return nil, err
	}
	lines[2] = ""
	if c.prints {
		lines[0] += "\nimport \"fmt\""
		for i, line := range lines {
			if strings.HasPrefix(line, "asmPrint(") {
				lines[i] = "fmt.Println" + line[len("asmPrint"):]
			}
		}
	}
	return format.Source([]byte(strings.Join(lines, "\n")))
}
