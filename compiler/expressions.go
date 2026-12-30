package compiler

import (
	"fmt"
	"maps"
	"strings"
	"text/scanner"
)

var predicates = map[string]string{
	"eq": "==", "ne": "!=", "lt": "<", "le": "<=", "gt": ">", "ge": ">=",
	"and": "&&", "or": "||",
}

func operator(n string) string {
	if op := arithmetic[n]; op != "" {
		return op
	}
	return predicates[n]
}

// Parenthesize every operation so only the operand tree determines grouping.
func (c *compiler) operation(n string, args []value, p scanner.Position) value {
	count := 2
	switch n {
	case "float", "len", "not":
		count = 1
	}
	if len(args) != count {
		fail(p, "%s expects %d operands, got %d", n, count, len(args))
	}
	a := args[0]
	switch n {
	case "float":
		if a.typ != "int" && a.typ != "float64" && c.types.bounds[a.typ] == "" {
			fail(p, "float expects a number")
		}
		return value{"float64(" + a.code + ")", "float64"}
	case "len":
		return value{"len(" + a.code + ")", "int"}
	case "not":
		if a.typ != "bool" {
			fail(p, "not expects a boolean")
		}
		return value{"(!" + a.code + ")", "bool"}
	}
	b := args[1]
	if a.typ != b.typ {
		fail(p, "%s requires matching types, got %s and %s", n, a.typ, b.typ)
	}
	if (n == "and" || n == "or") && a.typ != "bool" {
		fail(p, "%s expects booleans", n)
	}
	typ := a.typ
	if predicates[n] != "" {
		typ = "bool"
	}
	return value{"(" + a.code + " " + operator(n) + " " + b.code + ")", typ}
}

func (c *compiler) functionValue(n string, p scanner.Position) value {
	target, sig := c.lookupCallable(n, p)
	typ := sig.result
	if typ == "" {
		fail(p, "%s has no result", n)
	}
	var typeArgs []string
	if c.tok == "[" {
		typeArgs = c.typeArguments()
		target += "[" + strings.Join(typeArgs, ",") + "]"
	}
	args := c.arguments()
	if len(sig.registers.names) > 0 && len(typeArgs) == 0 {
		// Infer register bindings without compiling the function body.
		decl := "func " + target + sig.registers.declaration() + "(" + strings.Join(sig.args, ",") + ") " + typ + " {panic(0)}"
		inferred := c.infer(target, args, decl)
		for i := 0; i < inferred.TypeArgs.Len(); i++ {
			typeArgs = append(typeArgs, c.goTypeName(inferred.TypeArgs.At(i)))
		}
	}
	if len(typeArgs) > 0 {
		replace := sig.registers.bind(typeArgs, p)
		typ = replace(typ)
		// A generic construction may appear here before any concrete literal.
		base := sig.result
		for strings.HasPrefix(base, "[") {
			base = base[strings.IndexByte(base, ']')+1:]
		}
		if inst, ok := c.specializations[base]; ok {
			concrete := make([]string, len(inst.args))
			for i, arg := range inst.args {
				concrete[i] = replace(arg)
			}
			c.specialize(inst.base, concrete)
		}
	} else {
		site := callSite{name: n, pos: p, signature: signature{result: typ}}
		for _, arg := range args {
			site.args = append(site.args, arg.typ)
		}
		checkCall(site, sig)
	}
	return value{callCode(target, args), typ}
}

func callCode(target string, args []value) string {
	codes := make([]string, len(args))
	for i, v := range args {
		codes[i] = v.code
	}
	return target + "(" + strings.Join(codes, ",") + ")"
}

// A destination-first keyword can run inside an operand. Bind its inputs
// once, then expand the usual instruction in a local function scope. Keeping
// the call at the use site preserves short-circuiting and per-item evaluation.
func (c *compiler) keywordValue(n string, args []value, p scanner.Position) value {
	proj := c.project
	arity := len(proj.macros[n].params) - 1
	if arity < 0 {
		fail(p, "%s has no destination operand", n)
	}
	if len(args) != arity {
		fail(p, "%s expects %d input operands, got %d", n, arity, len(args))
	}
	outer := c.scope
	c.scope = newScope()
	c.types = outer.types
	maps.Copy(c.symbols, outer.symbols)
	maps.Copy(c.params, outer.params)
	maps.Copy(c.closures, outer.closures)
	fresh := func(i int) string {
		id := fmt.Sprintf("asmExpr%d_%d", proj.expansion+1, i)
		for proj.used[id] {
			id += "_"
		}
		proj.used[id] = true
		return id
	}
	dst := fresh(0)
	invocation := []lexeme{{scanner.Ident, n, p}, {scanner.Ident, dst, p}}
	var params []string
	for i, arg := range args {
		id := fresh(i + 1)
		c.symbols[id] = arg.typ
		params = append(params, name(id)+" "+arg.typ)
		invocation = append(invocation, lexeme{',', ",", p}, lexeme{scanner.Ident, id, p})
	}
	invocation = append(invocation, lexeme{';', ";", p})
	original := proj.output
	proj.output = nil
	proj.expand(invocation, map[string]bool{})
	body := proj.output
	proj.output = original

	saved, cursor, current, start := c.tokens, c.cursor, c.lexeme, c.start
	c.tokens = append(body, lexeme{')', ")", p})
	c.cursor = 0
	c.next()
	c.block(true)
	c.expect(")")
	c.finishScope()
	typ := c.symbols[dst]
	if typ == "" {
		fail(p, "%s must declare its first operand to be used as a value", n)
	}
	code := "func(" + strings.Join(params, ",") + ") " + typ + " {\n" + strings.Join(c.body, "\n") + "\nreturn " + name(dst) + "\n}"
	c.scope = outer
	c.tokens, c.cursor, c.lexeme, c.start = saved, cursor, current, start
	return value{callCode(code, args), typ}
}
