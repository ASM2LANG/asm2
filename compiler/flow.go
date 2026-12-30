package compiler

import (
	"fmt"
	"strings"
	"text/scanner"
)

type local struct {
	line                    int
	declaration, assignment string
}

type scope struct {
	locals          []local
	symbols, params map[string]string
	labels          map[string]int
	targets         map[string]bool
	jumps           []jump
	body            []string
	bodyPos         []scanner.Position
	result          string
	pushed          bool
}

type jump struct {
	label string
	pos   scanner.Position
}

func newScope() *scope {
	return &scope{symbols: map[string]string{}, params: map[string]string{}, labels: map[string]int{}, targets: map[string]bool{}}
}

func (c *compiler) label(n string) {
	if _, exists := c.labels[n]; exists {
		fail(c.start, "duplicate label %q", n)
	}
	c.labels[n] = len(c.body)
	c.emit("asmLabel_" + n + ":")
}

func (c *compiler) target() string {
	p := c.pos
	n := c.ident()
	c.expect(";")
	c.targets[n] = true
	c.jumps = append(c.jumps, jump{n, p})
	return "asmLabel_" + n
}

func (c *compiler) finishScope() {
	for _, j := range c.jumps {
		if _, ok := c.labels[j.label]; !ok {
			fail(j.pos, "unknown label %q", j.label)
		}
	}
	// Go rejects unused labels. Keep the line for source diagnostics.
	for n, i := range c.labels {
		if !c.targets[n] {
			c.body[i] = ""
		}
	}
	// Go forbids jumps over variable declarations. Reserve the storage at
	// entry but run each initializer only when execution reaches its line.
	if len(c.jumps) > 0 && len(c.locals) > 0 {
		var declarations []string
		var positions []scanner.Position
		for _, v := range c.locals {
			declarations = append(declarations, v.declaration)
			positions = append(positions, c.bodyPos[v.line])
			c.body[v.line] = v.assignment
		}
		c.body = append(declarations, c.body...)
		c.bodyPos = append(positions, c.bodyPos...)
	}

}

var branches = map[string]string{"je": "==", "jne": "!=", "jl": "<", "jle": "<=", "jg": ">", "jge": ">="}

func (c *compiler) compare() {
	left := c.expr()
	c.expect(",")
	compareNil := c.symbols["nil"] == "" && c.take("nil")
	right := value{"nil", left.typ}
	if !compareNil {
		right = c.expr()
	}
	c.expect(";")
	if left.typ != right.typ {
		fail(c.start, "cmp requires matching types, got %s and %s", left.typ, right.typ)
	}
	if branches[c.tok] == "" {
		fail(c.start, "cmp requires a conditional jump")
	}
	// Scope temporaries so an unrelated jump never crosses their declarations.
	c.emit("{")
	rhs := "asmRight"
	if compareNil {
		c.emit("var asmLeft " + left.typ + " = " + left.code)
		rhs = "nil"
	} else {
		c.emit("var asmLeft, asmRight " + left.typ + " = " + left.code + ", " + right.code)
	}
	for branches[c.tok] != "" {
		c.start = c.pos
		op := branches[c.tok]
		if op != "==" && op != "!=" && left.typ != "int" && left.typ != "float64" && left.typ != "string" {
			fail(c.start, "cannot order values of type %s", left.typ)
		}
		c.next()
		c.emit("if asmLeft " + op + " " + rhs + " { goto " + c.target() + " }")
	}
	c.emit("}")
}

var shortTypes = map[string]string{"int": "int", "string": "string", "float": "float64", "bool": "bool", "atom": "asmAtom"}

type signature struct {
	args   []string
	result string
}
type callSite struct {
	name string
	pos  scanner.Position
	signature
}

func (c *compiler) function() {
	start := c.start
	n := c.ident()
	if _, ok := c.functions[n]; ok {
		fail(start, "duplicate function %q", n)
	}
	outer := c.scope
	c.scope = newScope()
	c.expect("[")
	var params []string
	var sig signature
	if !c.take("]") {
		for {
			typ := c.fieldType()
			arg := c.fresh()
			c.symbols[arg] = typ
			c.params[arg] = "asmParam_" + arg
			params = append(params, c.params[arg]+" "+typ)
			sig.args = append(sig.args, typ)
			if c.take("]") {
				break
			}
			c.expect(",")
		}
	}
	header := "func asmFn_" + n + "(" + strings.Join(params, ",") + ")"
	if c.take("-") {
		c.expect(">")
		if !c.take("void") {
			c.result = c.fieldType()
			sig.result = c.result
			header += " (asmRet " + c.result + ")"
		}
	}
	c.functions[n] = sig
	c.expect("(")
	c.defs = append(c.defs, header+" {")
	c.defPos = append(c.defPos, start)
	c.block(true)
	c.start = c.pos
	c.expect(")")
	c.take(";")
	c.finishScope()
	if c.result != "" {
		if !c.pushed {
			fail(start, "function %q must set its result with push ret", n)
		}
		if c.body[len(c.body)-1] != "return" {
			c.emit("return")
		}
	}
	c.emit("}")
	c.defs = append(c.defs, c.body...)
	c.defPos = append(c.defPos, c.bodyPos...)
	c.scope = outer
}

func (c *compiler) arguments() []value {
	c.expect("(")
	var args []value
	if !c.take(")") {
		for {
			args = append(args, c.expr())
			if c.take(")") {
				break
			}
			c.expect(",")
		}
	}
	return args
}

func (c *compiler) call() {
	var dest value
	// A bare function name followed by '(' is a void call.
	n := c.ident()
	if c.tok != "(" && (c.tok != "." || c.symbols[n] != "") {
		dest = c.referenceTail(n, c.start)
		c.expect(",")
		n = c.ident()
	}
	if c.tok == "." {
		path, member := c.goMember(n)
		if dest.code == "" {
			code, _ := c.goInvocation(path, member)
			c.emit(code)
		} else {
			result := c.goValue(path, member)
			if result.typ != dest.typ {
				fail(c.start, "destination requires %s, got %s", dest.typ, result.typ)
			}
			c.emit(dest.code + " = " + result.code)
		}
		c.expect(";")
		return
	}
	site := callSite{name: n, pos: c.start, signature: signature{result: dest.typ}}
	var args []string
	for _, arg := range c.arguments() {
		args = append(args, arg.code)
		site.args = append(site.args, arg.typ)
	}
	c.expect(";")
	c.calls = append(c.calls, site)
	code := "asmFn_" + n + "(" + strings.Join(args, ",") + ")"
	if dest.code != "" {
		code = dest.code + " = " + code
	}
	c.emit(code)
}

// Defer signature checks to permit forward calls and mutual recursion.
func (c *compiler) checkCalls() {
	for _, call := range c.calls {
		sig, ok := c.functions[call.name]
		if !ok {
			fail(call.pos, "unknown function %q", call.name)
		}
		if len(sig.args) != len(call.args) {
			fail(call.pos, "%s expects %d arguments, got %d", call.name, len(sig.args), len(call.args))
		}
		for i, t := range sig.args {
			if t != call.args[i] {
				fail(call.pos, "%s argument %d requires %s, got %s", call.name, i+1, t, call.args[i])
			}
		}
		if sig.result != call.result {
			fail(call.pos, "%s result requires %s", call.name, resultDestination(sig.result))
		}
	}
}
func resultDestination(t string) string {
	if t == "" {
		return "no destination"
	}
	return fmt.Sprintf("a destination of type %s", t)
}
