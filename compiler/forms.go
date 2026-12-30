package compiler

import (
	"slices"
	"strconv"
	"text/scanner"
)

// A syntax value is a sequence of tokens. Balanced groups are single
// elements for first/rest, and retain their delimiters when emitted.
type macroEnv struct {
	p      *project
	call   lexeme
	params map[string]int
	args   [][]lexeme
}

func formSize(ts []lexeme) int {
	var stack []string
	for i, t := range ts {
		switch t.tok {
		case "(":
			stack = append(stack, ")")
		case "[":
			stack = append(stack, "]")
		case "{":
			stack = append(stack, "}")
		case ")", "]", "}":
			if len(stack) == 0 || stack[len(stack)-1] != t.tok {
				fail(t.pos, "mismatched macro delimiter %s", t.tok)
			}
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			return i + 1
		}
	}
	fail(ts[0].pos, "unterminated macro form")
	return 0
}
func (e macroEnv) charge(n int) {
	e.p.budget -= n
	if e.p.budget < 0 {
		fail(e.call.pos, "macro expansion limit exceeded")
	}
}
func (e macroEnv) eval(ts []lexeme, depth int) []lexeme {
	if ts[0].tok == "(" {
		return e.apply(ts[1:len(ts)-1], depth+1)
	}
	if i, ok := e.params[ts[0].tok]; ok {
		return e.args[i]
	}
	if ts[0].kind == scanner.Ident && ts[0].tok != "TRUE" && ts[0].tok != "FALSE" {
		fail(e.call.pos, "unbound macro name %q (use quote for literal syntax)", ts[0].tok)
	}
	return ts
}
func (e macroEnv) apply(ts []lexeme, depth int) []lexeme {
	if depth >= 64 || len(ts) == 0 {
		fail(e.call.pos, "empty or excessively deep macro form")
	}
	op, ts := ts[0].tok, ts[1:]
	switch op {
	case "quote":
		return ts
	case "quasiquote":
		var out []lexeme
		for len(ts) > 0 {
			if len(ts) > 1 && ts[0].tok == "(" && (ts[1].tok == "unquote" || ts[1].tok == "splice") {
				n := formSize(ts)
				expr := ts[2 : n-1]
				if len(expr) == 0 || formSize(expr) != len(expr) {
					fail(e.call.pos, "%s expects one form", ts[1].tok)
				}
				x := e.eval(expr, depth)
				if ts[1].tok == "splice" {
					if len(x) < 2 || formSize(x) != len(x) {
						fail(e.call.pos, "splice expects a delimited group")
					}
					x = x[1 : len(x)-1]
				}
				e.charge(len(x))
				out = append(out, x...)
				ts = ts[n:]
			} else {
				out = append(out, ts[0])
				ts = ts[1:]
			}
		}
		return out
	}
	var forms [][]lexeme
	for len(ts) > 0 {
		n := formSize(ts)
		forms = append(forms, ts[:n])
		ts = ts[n:]
	}
	arity := func(n int) {
		if len(forms) != n {
			fail(e.call.pos, "%s expects %d forms", op, n)
		}
	}
	arg := func(i int) []lexeme { return e.eval(forms[i], depth) }
	switch op {
	case "if":
		arity(3)
		test := arg(0)
		if len(test) != 1 || test[0].tok != "TRUE" && test[0].tok != "FALSE" {
			fail(e.call.pos, "macro if expects TRUE or FALSE")
		}
		if test[0].tok == "TRUE" {
			return arg(1)
		}
		return arg(2)
	case "equal":
		arity(2)
		word := "FALSE"
		if slices.EqualFunc(arg(0), arg(1), func(a, b lexeme) bool { return a.tok == b.tok }) {
			word = "TRUE"
		}
		return []lexeme{{scanner.Ident, word, e.call.pos}}
	case "first", "rest":
		arity(1)
		x := arg(0)
		if len(x) == 0 {
			fail(e.call.pos, "%s on empty syntax", op)
		}
		n := formSize(x)
		if op == "first" {
			return x[:n]
		}
		return x[n:]
	case "concat":
		var out []lexeme
		for i := range forms {
			x := arg(i)
			e.charge(len(x))
			out = append(out, x...)
		}
		return out
	case "repeat":
		arity(2)
		count := arg(0)
		if len(count) != 1 {
			fail(e.call.pos, "repeat expects an integer literal")
		}
		n, err := strconv.Atoi(count[0].tok)
		if err != nil || n < 0 {
			fail(e.call.pos, "repeat expects a nonnegative decimal integer")
		}
		x := arg(1)
		if len(x) == 0 {
			return nil
		}
		if n > e.p.budget/len(x) {
			fail(e.call.pos, "macro expansion limit exceeded")
		}
		e.charge(n * len(x))
		return slices.Repeat(x, n)
	}
	fail(e.call.pos, "unknown macro form %q", op)
	return nil
}
