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

// A token declaration is both a positioned data value and a lexical rule.
func (c *compiler) customToken() {
	c.files, c.words = true, true
	pos := c.pos
	n := c.fresh()
	c.expect(",")
	v := c.expr()
	switch v.typ {
	case "string", "int", "bool", "float64", "asmAtom":
	default:
		fail(pos, "token requires a scalar value")
	}
	c.expect(";")
	code := "asmCustomToken(" + strings.Join([]string{strconv.Quote(n), v.code, strconv.Quote(pos.Filename), strconv.Itoa(pos.Line), strconv.Itoa(pos.Column), strconv.Itoa(pos.Offset)}, ",") + ")"
	c.symbols[n] = "asmDocument"
	c.emit("var " + name(n) + " asmDocument = " + code)
	c.locals = append(c.locals, local{len(c.body) - 1, "var " + name(n) + " asmDocument", name(n) + " = " + code})
	c.emit("_ = " + name(n))
}

//go:generate go run ./internal/genink
//go:embed analysis_runtime.go
var analysisSource string

func withAnalysisRuntime(data string) string {
	_, src, _ := strings.Cut(analysisSource, "package compiler")
	imports, body, _ := strings.Cut(src, "// BEGIN ANALYSIS RUNTIME")
	return imports + data + body
}

// CheckInk checks the demo dialect without executing any instructions.
func CheckInk(file, source string) error {
	_, err := analyzeInk(file, source)
	return err
}

// TranspileInk lowers checked Ink into standalone asm2 instructions.
func TranspileInk(file, source string) ([]byte, error) {
	plan, err := analyzeInk(file, source)
	if err != nil {
		return nil, err
	}
	return []byte(asmInkTranspile(plan)), nil
}

func analyzeInk(file, source string) (asmDocument, error) {
	var stream, program asmDocument
	output := asmCustomToken("say", "print", file, 1, 1, 0)
	err := asmLex(&stream, source, file, output)
	if err == nil {
		err = asmAnalyze(&program, stream, asmInkParse, asmInkCheck)
	}
	if e, ok := err.(*asmParseError); ok {
		return program, &Error{file, e.pos.Line, e.pos.Column, e.msg}
	}
	return program, err
}
