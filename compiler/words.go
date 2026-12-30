package compiler

import (
	_ "embed"
	"strconv"
	"strings"
)

//go:embed word_runtime.go
var wordSource string

// Keep imports before the AON declarations that define Document and Atom.
func withWordRuntime(data string) string {
	_, src, _ := strings.Cut(wordSource, "package compiler")
	imports, body, _ := strings.Cut(src, "// BEGIN WORD RUNTIME")
	return imports + data + body
}

// ifparse "let", .word, "=", .integer, at, tokens, cursor; then_do bind;
// parse ifparse, "let", is, in, source; then_do keyword;
func (c *compiler) ifParse() {
	c.files, c.words = true, true
	var pattern []string
	for {
		p := c.pos
		v := c.expr()
		if v.typ != "string" && v.typ != "asmAtom" {
			fail(p, "ifparse expects token text or a token kind")
		}
		pattern = append(pattern, v.code)
		c.expect(",")
		if c.take("is") {
			c.expect(",")
			break
		}
		if c.tok == "in" || c.tok == "at" {
			break
		}
	}
	search := c.take("in")
	if !search {
		c.expect("at")
	}
	c.expect(",")
	source := c.expr()
	if source.typ != "string" && source.typ != "asmDocument" {
		fail(c.start, "ifparse requires a string or token document")
	}
	at, found := "0", "nil"
	if !search {
		c.expect(",")
		index := c.expr()
		if index.typ != "int" {
			fail(c.start, "at requires an integer index")
		}
		at = index.code
	} else if c.take(",") {
		index := c.reference()
		if index.typ != "int" {
			fail(c.start, "in requires an integer destination for the match index")
		}
		found = "&" + index.code
	}
	c.expect(";")
	c.expect("then_do")
	c.take(",")
	label := c.target()
	args := []string{source.code, strconv.FormatBool(search), at, found}
	c.emit("if asmMatches(" + strings.Join(append(args, pattern...), ",") + ") { goto " + label + " }")
}
