package compiler

import (
	"fmt"
	"strings"
	"text/scanner"
)

// collect creates a typed slice or folds into one accumulator.
// The iterator lives only in the projection
// and predicates, and the range expression is evaluated once.
func (c *compiler) collect(fold bool) {
	dst := c.fresh()
	c.expect(",")
	item := c.ident()
	c.expect("in")
	var src value
	elem := "int"
	indices := c.tok == "range" && c.cursor < len(c.tokens) && c.tokens[c.cursor].tok == "("
	if indices {
		c.next()
		c.expect("(")
		src = c.expr()
		c.expect(")")
		if src.typ != "int" {
			fail(c.start, "range requires an integer count")
		}
	} else {
		src = c.expr()
		if !strings.HasPrefix(src.typ, "[") {
			fail(c.start, "expected an array or slice, got %s", src.typ)
		}
		elem = src.typ[strings.IndexByte(src.typ, ']')+1:]
	}
	var seed value
	var accType string
	if fold {
		if item == dst {
			fail(c.start, "fold requires distinct accumulator and iterator names")
		}
		c.expect(",")
		literal := c.kind == scanner.Int || (c.tok == "-" && c.cursor < len(c.tokens) && c.tokens[c.cursor].kind == scanner.Int)
		seed = c.expr()
		accType = seed.typ
		// A literal seed can take the element type, including a numeric type register.
		bound := c.types.bounds[elem]
		if literal && (elem == "float64" || bound == "number" || bound == "integer") {
			accType = elem
		}
		c.symbols[dst] = accType
	}
	if item == "TRUE" || item == "FALSE" || item == "Document" || c.enums[item] != nil || c.structs[name(item)] != nil {
		fail(c.start, "invalid iterator %q", item)
	}
	old, param := c.symbols[item], c.params[item]
	id := fmt.Sprintf("asmItem%d", c.cursor)
	c.symbols[item], c.params[item] = elem, id
	var guards []string
	for c.take(",") {
		subject := value{id, elem}
		if c.take("cmp") {
			subject = c.collectValue()
			c.expect(",")
		}
		if branches[c.tok] == "" {
			fail(c.pos, "expected comparison such as jg or jne")
		}
		guards = append(guards, c.pattern(subject))
	}
	result := value{id, elem}
	if fold || c.tok == "-" {
		c.expect("-")
		c.expect(">")
		result = c.collectValue()
	}
	c.expect(";")
	if old == "" {
		delete(c.symbols, item)
	} else {
		c.symbols[item] = old
	}
	if param == "" {
		delete(c.params, item)
	} else {
		c.params[item] = param
	}
	typ := "[]" + result.typ
	out := name(dst)
	init := typ + "{}"
	update := out + " = append(" + out + ", " + result.code + ")"
	if fold {
		typ, init = accType, seed.code
		update = out + " = " + result.code
	}
	c.symbols[dst] = typ
	decl := "var " + out + " " + typ
	assign := out + " = " + init
	c.locals = append(c.locals, local{len(c.body), decl, assign})
	c.emit(decl + " = " + init)
	iter := "_, " + id
	if indices {
		iter = id
	}
	c.emit("for " + iter + " := range " + src.code + " {")
	c.emit("_ = " + id)
	if len(guards) > 0 {
		c.emit("if " + strings.Join(guards, " && ") + " {")
	}
	c.emit(update)
	if len(guards) > 0 {
		c.emit("}")
	}
	c.emit("}")
}

func (c *compiler) collectValue() value {
	if op := arithmetic[c.tok]; op != "" {
		c.next()
		a := c.expr()
		c.expect(",")
		b := c.expr()
		if a.typ != b.typ {
			fail(c.start, "collect arithmetic requires matching types")
		}
		return value{a.code + " " + op + " " + b.code, a.typ}
	} else if c.take("call") {
		fn, typ := c.callable(c.ident(), c.start)
		if typ == "" {
			fail(c.start, "collect needs a function with a result")
		}
		var args []string
		for _, arg := range c.arguments() {
			args = append(args, arg.code)
		}
		return value{fn.code + "(" + strings.Join(args, ",") + ")", typ}
	}
	return c.expr()
}

// A length guard precedes all indexing. Slice the addressable array first
// so even a longer pattern is safe to compile against a fixed array.
func (c *compiler) pattern(subject value) string {
	if c.take("_") {
		return "true"
	}
	if c.take("{") {
		fields := c.structs[subject.typ]
		if fields == nil {
			fail(c.start, "field pattern requires a construction")
		}
		seen := map[string]bool{}
		var parts []string
		for {
			field := c.ident()
			if fields[field] == "" || seen[field] {
				fail(c.start, "unknown or repeated pattern field %q", field)
			}
			seen[field] = true
			c.expect(":")
			parts = append(parts, c.pattern(value{subject.code + "." + name(field), fields[field]}))
			if c.take("}") {
				break
			}
			c.expect(",")
		}
		return strings.Join(parts, " && ")
	}
	if c.take("[") {
		if !strings.HasPrefix(subject.typ, "[") {
			fail(c.start, "sequence pattern requires an array or slice")
		}
		elem := subject.typ[strings.IndexByte(subject.typ, ']')+1:]
		var parts []string
		if !c.take("]") {
			for {
				code := fmt.Sprintf("%s[:][%d]", subject.code, len(parts))
				parts = append(parts, c.pattern(value{code, elem}))
				if c.take("]") {
					break
				}
				c.expect(",")
			}
		}
		size := fmt.Sprintf("len(%s) == %d", subject.code, len(parts))
		return strings.Join(append([]string{size}, parts...), " && ")
	}
	op := branches[c.tok]
	if op != "" {
		c.next()
	} else {
		op = "=="
	}
	if subject.typ == "error" && c.take("nil") {
		return subject.code + op + "nil"
	}
	v := c.expr()
	if v.typ != subject.typ {
		fail(c.start, "pattern requires %s, got %s", subject.typ, v.typ)
	}
	return subject.code + " " + op + " " + v.code
}

func (c *compiler) matchBlock() {
	subject := c.expr()
	id := fmt.Sprintf("asmMatch%d", c.cursor)
	c.expect("(")
	c.hoistLocals = true
	c.emit("switch " + id + " := " + subject.code + "; {")
	c.expect("case")
	for {
		wildcard := c.tok == "_"
		patterns := []string{c.pattern(value{id, subject.typ})}
		for !wildcard && c.take(",") {
			if c.tok == "_" {
				fail(c.pos, "wildcard requires its own final case")
			}
			patterns = append(patterns, c.pattern(value{id, subject.typ}))
		}
		c.expect("(")
		if wildcard {
			c.emit("default:")
		} else {
			c.emit("case " + strings.Join(patterns, ",") + ":")
		}
		c.emit("_ = " + id)
		c.block(true)
		c.expect(")")
		c.take(";")
		if c.take(")") {
			break
		}
		if wildcard {
			fail(c.pos, "wildcard must be the last case")
		}
		c.expect("case")
	}
	c.take(";")
	c.emit("}")
}
