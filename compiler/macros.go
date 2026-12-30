package compiler

import (
	"fmt"
	"text/scanner"
)

type macro struct {
	lisp, keyword bool
	params        map[string]int
	body          []lexeme
}

func (p *project) define(c *compiler) {
	pos := c.pos
	keyword := c.tok == "keyword"
	lisp := c.tok == "defmacro"
	c.next()
	name := c.ident()
	if _, ok := p.macros[name]; ok {
		fail(pos, "duplicate macro %q", name)
	}
	if keyword {
		if _, ok := fileOps[name]; ok {
			fail(pos, "cannot redefine instruction %q", name)
		}
		if operator(name) != "" || name == "not" || name == "len" || name == "float" {
			fail(pos, "cannot redefine instruction %q", name)
		}
		switch name {
		case "keyword", "macro", "defmacro", "import", "alias", "var", "const", "construction", "enum", "fn", "closure", "call", "call_from_go", "push", "ret", "jmp", "cmp", "je", "jne", "jl", "jle", "jg", "jge", "mov", "add", "sub", "mul", "div", "mod", "print", "say", "repeat", "collect", "fold", "match", "case", "reject", "embed", "token", "ifparse", "then_do", "parse", "try":
			fail(pos, "cannot redefine instruction %q", name)
		}
		c.expect(",")
	}
	m := macro{keyword: keyword, lisp: lisp, params: map[string]int{}}
	c.expect("[")
	if !c.take("]") {
		for {
			if keyword {
				c.expect("%")
			}
			param := c.ident()
			if _, ok := m.params[param]; ok {
				fail(pos, "duplicate macro parameter %q", param)
			}
			m.params[param] = len(m.params)
			if c.take("]") {
				break
			}
			c.expect(",")
		}
	}
	c.expect("(")
	depth := 1
	for depth > 0 {
		if c.kind == scanner.EOF {
			fail(pos, "unterminated macro %q", name)
		}
		if c.tok == "(" {
			depth++
		}
		if c.tok == ")" {
			depth--
		}
		if depth != 0 {
			m.body = append(m.body, c.lexeme)
		}
		c.next()
	}
	c.take(";")
	for i, t := range m.body {
		if keyword && t.tok == "%" && (i == 0 || m.body[i-1].tok != "%") && i+1 < len(m.body) && m.body[i+1].kind == scanner.Ident {
			if _, ok := m.params[m.body[i+1].tok]; !ok {
				fail(t.pos, "unknown keyword parameter %%%s", m.body[i+1].tok)
			}
			m.body[i].tok = "$"
			continue
		}
		if t.tok == "$" {
			if lisp {
				fail(t.pos, "use (unquote parameter) in defmacro")
			}
			if i+1 == len(m.body) {
				fail(t.pos, "expected parameter after $")
			}
			if _, ok := m.params[m.body[i+1].tok]; !ok {
				fail(t.pos, "unknown macro parameter %q", m.body[i+1].tok)
			}
		}
		if t.tok == "%" && (i == 0 || m.body[i-1].tok != "%") {
			if i+1 < len(m.body) && m.body[i+1].kind == scanner.Ident {
				continue
			}
			if i+2 >= len(m.body) || m.body[i+1].tok != "%" || m.body[i+2].kind != scanner.Ident {
				fail(t.pos, "expected %%%% followed by a macro-local name")
			}
		}
	}
	p.macros[name] = m
}

// Only split on commas at argument depth zero. Arrays, Go calls and
// construction literals are passed as intact token sequences.
func macroArgs(ts []lexeme, keyword bool) ([][]lexeme, int) {
	pos := ts[0].pos
	if !keyword && (len(ts) < 3 || ts[2].tok != "(") {
		fail(pos, "expected ( after macro name!")
	}
	var args [][]lexeme
	start, depth := 3, 0
	end := ")"
	if keyword {
		start, end = 1, ";"
	}
	for i := start; i < len(ts); i++ {
		t := ts[i].tok
		if depth == 0 && (t == "," || t == end) {
			if i > start {
				args = append(args, ts[start:i])
			} else if t == "," || len(args) > 0 {
				fail(pos, "empty macro argument")
			}
			if t == end {
				if keyword {
					return args, i + 1
				}
				if i+1 >= len(ts) || ts[i+1].tok != ";" {
					fail(pos, "expected ; after macro invocation")
				}
				return args, i + 2
			}
			start = i + 1
			continue
		}
		switch t {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
			if depth < 0 {
				fail(pos, "expected ; after invocation")
			}
		case ";":
			if depth <= 0 {
				fail(pos, "unexpected ; in macro argument")
			}
		}
	}
	if keyword {
		fail(pos, "expected ; after keyword invocation")
	}
	fail(pos, "unterminated macro invocation")
	return nil, 0
}

// Bare keywords only expand as instructions. In particular, leave names
// inside ordinary argument lists, field access, labels and declarations alone.
func (p *project) instruction(ts []lexeme) bool {
	if len(ts) < 2 {
		return false
	}
	switch ts[1].tok {
	case ":", ",", ")", "(", "!":
		return false
	}
	if len(p.output) == 0 {
		return true
	}
	prev := p.output[len(p.output)-1]
	if prev.kind == fileBoundary {
		return true
	}
	switch prev.tok {
	case ";", ")":
		return true
	case "(", ":":
		depth := 0
		for _, t := range ts[1:] {
			switch t.tok {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				if depth == 0 {
					return false
				}
				depth--
			case ";":
				if depth == 0 {
					return true
				}
			}
		}
	}
	return false
}

func (p *project) expand(ts []lexeme, active map[string]bool) {
	for len(ts) > 0 {
		call := ts[0]
		if call.tok == "embed" && len(ts) > 1 && (ts[1].kind == inlineGo || ts[1].kind == scanner.String || ts[1].kind == scanner.RawString) {
			ts = ts[p.embed(ts, active):]
			continue
		}
		m, ok := p.macros[call.tok]
		bare := m.keyword && p.instruction(ts)
		if !bare && (len(ts) < 2 || call.kind != scanner.Ident || ts[1].tok != "!") {
			p.output = append(p.output, call)
			ts = ts[1:]
			continue
		}
		if !ok {
			fail(call.pos, "unknown macro %q", call.tok)
		}
		if active[call.tok] || len(active) >= 64 {
			fail(call.pos, "recursive or excessively deep macro expansion of %q", call.tok)
		}
		args, consumed := macroArgs(ts, bare)
		if len(args) != len(m.params) {
			if bare {
				fail(call.pos, "%s expects %d operands, got %d", call.tok, len(m.params), len(args))
			}
			fail(call.pos, "%s! expects %d arguments, got %d", call.tok, len(m.params), len(args))
		}
		p.expansion++
		locals := map[string]string{}
		var body []lexeme
		for i := 0; i < len(m.body); i++ {
			t := m.body[i]
			t.pos = call.pos
			switch t.tok {
			case "$":
				i++
				arg := args[m.params[m.body[i].tok]]
				p.budget -= len(arg)
				body = append(body, arg...)
			case "%":
				if m.body[i+1].tok != "%" {
					p.budget--
					body = append(body, t)
					break
				}
				i += 2
				t.kind = scanner.Ident
				local := m.body[i].tok
				if locals[local] == "" {
					candidate := fmt.Sprintf("asmMacro%d_%s", p.expansion, local)
					for p.used[candidate] {
						candidate += "_"
					}
					p.used[candidate] = true
					locals[local] = candidate
				}
				t.tok = locals[local]
				fallthrough
			default:
				p.budget--
				body = append(body, t)
			}
			if p.budget < 0 {
				fail(call.pos, "macro expansion limit exceeded")
			}
		}
		if m.lisp {
			env := macroEnv{p, call, m.params, args}
			body = env.apply(body, 0)
		}
		active[call.tok] = true
		p.expand(body, active)
		delete(active, call.tok)
		ts = ts[consumed:]
	}
}
