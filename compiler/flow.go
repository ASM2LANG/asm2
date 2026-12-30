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
	types           typeRegisters
	locals          []local
	symbols, params map[string]string
	closures        map[string]signature
	labels          map[string]int
	targets         map[string]bool
	jumps           []jump
	body            []string
	bodyPos         []scanner.Position
	result          string
	pushed          bool
	hoistLocals     bool
}

type jump struct {
	label string
	pos   scanner.Position
}

func newScope() *scope {
	return &scope{closures: map[string]signature{}, symbols: map[string]string{}, params: map[string]string{}, labels: map[string]int{}, targets: map[string]bool{}}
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
	// Loops and match arms also share their surrounding asm2 variable scope.
	if (len(c.jumps) > 0 || c.hoistLocals) && len(c.locals) > 0 {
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
		if op != "==" && op != "!=" && left.typ != "int" && left.typ != "float64" && left.typ != "string" && c.types.bounds[left.typ] == "" {
			fail(c.start, "cannot order values of type %s", left.typ)
		}
		c.next()
		c.emit("if asmLeft " + op + " " + rhs + " { goto " + c.target() + " }")
	}
	c.emit("}")
}

var shortTypes = map[string]string{"int": "int", "string": "string", "float": "float64", "bool": "bool", "atom": "asmAtom"}

type signature struct {
	registers typeRegisters
	args      []string
	result    string
}
type callSite struct {
	explicit []string
	name     string
	pos      scanner.Position
	signature
}

func (c *compiler) functionHeader(n string) (string, signature) {
	regs, typeDecl := c.registers()
	if typeDecl != "" {
		c.types = regs
	}
	c.expect("[")
	var params []string
	sig := signature{registers: regs}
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
	header := "func asmFn_" + n + typeDecl + "(" + strings.Join(params, ",") + ")"
	if c.take("-") {
		c.expect(">")
		if !c.take("void") {
			sig.result = c.fieldType()
			header += " (asmRet " + sig.result + ")"
		}
	}
	return header, sig
}

func (s signature) goType() string {
	t := "func(" + strings.Join(s.args, ",") + ")"
	if s.result != "" {
		t += " " + s.result
	}
	return t
}

func (c *compiler) function(closure bool) {
	start := c.start
	var n string
	if closure {
		n = c.fresh()
	} else {
		n = c.ident()
		if _, ok := c.functions[n]; ok {
			fail(start, "duplicate function %q", n)
		}
	}
	outer := c.scope
	c.scope = newScope()
	if closure {
		c.types = outer.types
	}
	header, sig := c.functionHeader(n)
	c.result = sig.result
	if closure {
		if len(sig.registers.names) > 0 {
			fail(start, "closures cannot declare type registers")
		}
		// Declare storage separately so recursion works and a jump can skip
		// initialization without crossing a Go declaration.
		outer.closures[n] = sig
		outer.symbols[n] = sig.goType()
		for key, t := range outer.symbols {
			if c.symbols[key] != "" {
				continue
			}
			c.symbols[key] = t
			if param := outer.params[key]; param != "" {
				c.params[key] = param
			}
			if local, ok := outer.closures[key]; ok {
				c.closures[key] = local
			}
		}
		header = name(n) + " = func" + strings.TrimPrefix(header, "func asmFn_"+n)
	} else {
		c.functions[n] = sig
	}
	c.expect("(")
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
	inner := c.scope
	c.scope = outer
	if closure {
		c.start = start
		decl := "var " + name(n) + " " + sig.goType()
		c.locals = append(c.locals, local{len(c.body), decl, ""})
		c.emit(decl)
		c.emit("_ = " + name(n))
		c.emit(header + " {")
		c.body = append(c.body, inner.body...)
		c.bodyPos = append(c.bodyPos, inner.bodyPos...)
	} else {
		c.defs = append(c.defs, header+" {")
		c.defPos = append(c.defPos, start)
		c.defs = append(c.defs, inner.body...)
		c.defPos = append(c.defPos, inner.bodyPos...)
	}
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
	if c.tok != "(" && ((c.tok != "." && c.tok != "[") || c.symbols[n] != "") {
		var member string
		dest, member = c.refOrMethod(n, c.start)
		if member != "" {
			code, _ := c.method(dest, member)
			c.expect(";")
			c.emit(code)
			return
		}
		c.expect(",")
		n = c.ident()
	}
	if c.tok == "." {
		if c.symbols[n] != "" {
			receiver, member := c.refOrMethod(n, c.start)
			if member == "" {
				fail(c.start, "expected a method call")
			}
			c.storeResult(dest, c.singleResult(c.method(receiver, member)))
			c.expect(";")
			return
		}
		path, member := c.goMember(n)
		if dest.code == "" {
			code, _ := c.goInvocation(path, member)
			c.emit(code)
		} else {
			c.storeResult(dest, c.goValue(path, member))
		}
		c.expect(";")
		return
	}
	site := callSite{name: n, pos: c.start, signature: signature{result: dest.typ}}
	if c.tok == "[" {
		site.explicit = c.typeArguments()
	}
	var args []string
	for _, arg := range c.arguments() {
		args = append(args, arg.code)
		site.args = append(site.args, arg.typ)
	}
	c.expect(";")
	target := "asmFn_" + n
	if sig, ok := c.closures[n]; ok {
		checkCall(site, sig)
		target = name(n)
	} else {
		c.calls = append(c.calls, site)
	}
	if len(site.explicit) > 0 {
		target += "[" + strings.Join(site.explicit, ",") + "]"
	}
	code := target + "(" + strings.Join(args, ",") + ")"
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
		checkCall(call, sig)
	}
}
func checkCall(call callSite, sig signature) {
	if len(sig.args) != len(call.args) {
		fail(call.pos, "%s expects %d arguments, got %d", call.name, len(sig.args), len(call.args))
	}
	if len(call.explicit) > 0 {
		sig.registers.bind(call.explicit, call.pos)
	}
	if len(sig.registers.names) > 0 {
		// Go infers type arguments from operands and checks constraints.
		if (call.result == "") != (sig.result == "") {
			fail(call.pos, "%s result requires %s", call.name, resultDestination(sig.result))
		}
		return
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
func resultDestination(t string) string {
	if t == "" {
		return "no destination"
	}
	return fmt.Sprintf("a destination of type %s", t)
}

func (c *compiler) storeResult(dest, result value) {
	if result.typ != dest.typ {
		fail(c.start, "destination requires %s, got %s", dest.typ, result.typ)
	}
	c.emit(dest.code + " = " + result.code)
}
