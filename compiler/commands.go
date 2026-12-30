package compiler

import (
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
)

func (c *compiler) say() {
	c.prints = true
	args := []string{c.expr().code}
	for c.take(",") {
		args = append(args, c.expr().code)
	}
	c.expect(";")
	c.emit("asmPrint(" + strings.Join(args, ",") + ")")
}

// Count once. Hidden storage is hoisted with the other locals when a
// jump might cross it. The body uses the enclosing instruction scope.
func (c *compiler) repeatBlock() {
	n := c.expr()
	if n.typ != "int" {
		fail(c.start, "repeat requires an integer count")
	}
	single := c.take("-")
	if single {
		c.expect(">")
	} else {
		c.take(",")
		c.expect("(")
	}
	c.hoistLocals = true
	id := fmt.Sprintf("asmRepeat%d", c.cursor)
	decl := "var " + id + " int"
	assign := id + " = " + n.code
	c.locals = append(c.locals, local{len(c.body), decl, assign})
	c.emit(decl + " = " + n.code)
	c.emit("for ; " + id + " > 0; " + id + "-- {")
	if single {
		c.say()
	} else {
		c.block(true)
		c.expect(")")
		c.take(";")
	}
	c.emit("}")
}

func (c *compiler) reject() {
	c.files, c.words = true, true
	t := c.expr()
	c.expect(",")
	msg := c.expr()
	c.expect(";")
	if t.typ != "asmDocument" || msg.typ != "string" {
		fail(c.start, "reject expects a token Document and a string")
	}
	c.emit("asmReject(" + t.code + "," + msg.code + ")")
}

// Embed source at a statement boundary. Use the normal lexer and expand
// macros in the injected instructions with the caller's remaining budget.
func (p *project) embed(ts []lexeme, active map[string]bool) int {
	t := ts[1]
	if len(ts) < 3 || ts[2].tok != ";" {
		fail(t.pos, "expected ; after embed source")
	}
	if p.embeds >= 32 {
		fail(t.pos, "embed nesting limit exceeded")
	}
	var src string
	if t.kind == inlineGo {
		src = strings.TrimPrefix(t.tok, "\x00")
	} else {
		var err error
		src, err = strconv.Unquote(t.tok)
		if err != nil {
			fail(t.pos, "invalid embedded source")
		}
	}
	width := 1
	if t.kind == inlineGo {
		width = 3
	}
	tokens := lex(t.pos.Filename, src)
	tokens = tokens[:len(tokens)-1]
	p.budget -= len(tokens)
	if p.budget < 0 {
		fail(t.pos, "embed expansion limit exceeded")
	}
	for i := range tokens {
		pos := &tokens[i].pos
		if t.kind == scanner.String {
			*pos = t.pos
		} else {
			if pos.Line == 1 {
				pos.Column += t.pos.Column + width - 1
			}
			pos.Line += t.pos.Line - 1
			pos.Offset += t.pos.Offset + width
		}
		if tokens[i].kind == scanner.Ident {
			p.used[tokens[i].tok] = true
		}
	}
	p.embeds++
	p.expand(tokens, active)
	p.embeds--
	return 3
}
