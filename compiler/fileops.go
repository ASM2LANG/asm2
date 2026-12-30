package compiler

import (
	_ "embed"
	"strconv"
	"strings"
)

//go:embed aon.go
var aonSource string

func CheckAON(file, text string) error {
	_, err := asmParse(file, text)
	if e, ok := err.(*asmParseError); ok {
		return &Error{file, e.pos.Line, e.pos.Column, e.msg}
	}
	return err
}

// Each instruction has a destination (possibly absent), fixed inputs,
// and optionally a sequence of string keys and integer indexes.
var fileOps = map[string]struct {
	dst    string
	inputs []string
	path   bool
}{
	"lex":              {"asmDocument", []string{"string"}, false},
	"staticly_analyze": {"asmDocument", []string{"asmDocument"}, false},
	"tokenize":         {"asmDocument", []string{"string"}, false},
	"readfile":         {"string", []string{"string"}, false},
	"writefile":        {"", []string{"string", "string"}, false},
	"load":             {"asmDocument", []string{"string"}, false},
	"save":             {"", []string{"string", "asmDocument"}, false},
	"parse":            {"asmDocument", []string{"string"}, false},
	"encode":           {"string", []string{"asmDocument"}, false},
	"split":            {"asmDocument", []string{"string", "string"}, false},
	"get":              {"value", []string{"asmDocument"}, true},
	"countof":          {"int", []string{"asmDocument"}, true},
	"set":              {"asmDocument", []string{"value"}, true},
}

func (c *compiler) fileOp(op string) {
	c.files = true
	catch := ""
	if op == "try" {
		dst := c.reference()
		if dst.typ != "error" {
			fail(c.start, "try requires an error variable")
		}
		catch = dst.code
		c.expect(",")
		op = c.ident()
	}
	spec, ok := fileOps[op]
	if !ok {
		fail(c.start, "expected file instruction, got %q", op)
	}
	check := func(v value, want string) {
		if want == "value" {
			switch v.typ {
			case "asmDocument", "string", "int", "float64", "asmAtom", "bool":
				return
			}
		}
		if v.typ != want {
			fail(c.start, "%s expects %s, got %s", op, want, v.typ)
		}
	}
	dst := "nil"
	if spec.dst != "" {
		d := c.reference()
		check(d, spec.dst)
		dst = "&" + d.code
		c.expect(",")
	}
	args := []string{strconv.Quote(op), dst}
	for i, t := range spec.inputs {
		if i > 0 {
			c.expect(",")
		}
		v := c.expr()
		check(v, t)
		args = append(args, v.code)
	}
	if op == "lex" || op == "tokenize" {
		c.words = true
		for c.take(",") {
			v := c.expr()
			if op != "lex" || v.typ != "asmDocument" {
				check(v, "string")
			}
			args = append(args, v.code)
		}
	}
	if op == "staticly_analyze" {
		for c.take(",") {
			v := c.expr()
			if v.typ != "func(asmDocument) asmDocument" {
				fail(c.start, "analysis pass requires fn [Document] -> Document")
			}
			args = append(args, v.code)
		}
		if len(args) == 3 {
			c.defaultInk = true
			args = append(args, "asmInkParse", "asmInkCheck")
		}
	}
	for spec.path && c.take(",") {
		v := c.expr()
		if v.typ != "string" && v.typ != "int" {
			fail(c.start, "path requires string keys or integer indexes")
		}
		args = append(args, v.code)
	}
	c.expect(";")
	call := "asmFile(" + strings.Join(args, ",") + ")"
	if op == "tokenize" {
		call = "asmTokenize(" + strings.Join(args[1:], ",") + ")"
	}
	if op == "lex" {
		call = "asmLex(" + strings.Join(args[1:], ",") + ")"
	}
	if op == "staticly_analyze" {
		c.words = true
		call = "asmAnalyze(" + strings.Join(args[1:], ",") + ")"
	}
	if catch != "" {
		c.emit(catch + " = " + call)
	} else {
		c.emit("asmMust(" + call + ")")
	}
}
