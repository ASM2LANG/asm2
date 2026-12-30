package compiler

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"text/scanner"
)

// A boundary is invisible between statements, but cannot complete a partial
// declaration or instruction in the preceding file.
const fileBoundary rune = -100

type lexeme struct {
	kind rune
	tok  string
	pos  scanner.Position
}
type lexer struct {
	lexeme
	s      scanner.Scanner
	source []byte
}

func lex(filename, source string) []lexeme {
	var l lexer
	l.source = []byte(source)
	l.s.Init(strings.NewReader(source))
	l.s.Filename = filename
	l.s.Mode = scanner.GoTokens &^ scanner.ScanChars
	l.s.Error = func(s *scanner.Scanner, msg string) { fail(s.Pos(), "%s", msg) }
	var tokens []lexeme
	for {
		l.scan()
		tokens = append(tokens, l.lexeme)
		if l.kind == scanner.EOF {
			return tokens
		}
	}
}

// ImportPath resolves a quoted, relative asm2 filename against its importer.
func ImportPath(importer, quoted string) (string, error) {
	if strings.HasPrefix(quoted, "“") && strings.HasSuffix(quoted, "”") {
		quoted = strconv.Quote(strings.TrimSuffix(strings.TrimPrefix(quoted, "“"), "”"))
	}
	rel, err := strconv.Unquote(quoted)
	if err != nil || filepath.IsAbs(rel) || filepath.Ext(rel) != ".asm2" {
		return "", fmt.Errorf("expected a relative .asm2 import path")
	}
	return filepath.Join(filepath.Dir(importer), rel), nil
}

type project struct {
	read      func(string) ([]byte, error)
	visited   map[string]bool
	active    map[string]bool
	macros    map[string]macro
	files     [][]lexeme
	output    []lexeme
	expansion int
	embeds    int
	used      map[string]bool
	budget    int
}

func projectTokens(filename, source string, read func(string) ([]byte, error)) []lexeme {
	p := project{
		read: read, visited: map[string]bool{}, active: map[string]bool{},
		macros: map[string]macro{}, used: map[string]bool{}, budget: 1_000_000,
	}
	p.load(filename, source)
	for i, file := range p.files {
		p.expand(file[:len(file)-1], map[string]bool{})
		end := file[len(file)-1]
		if i != len(p.files)-1 {
			end.kind = fileBoundary
		}
		p.output = append(p.output, end)
	}
	return p.output
}

// Collect definitions before expanding calls. Dependencies precede their
// importers in declaration order, even in a diamond-shaped import graph.
func (p *project) load(filename, source string) {
	key := filepath.Clean(filename)
	p.active[key] = true
	c := compiler{tokens: lex(filename, source)}
	for _, t := range c.tokens {
		if t.kind == scanner.Ident {
			p.used[t.tok] = true
		}
	}
	c.next()
	var file []lexeme
	depth := 0
	boundary := true
	for c.kind != scanner.EOF {
		if depth == 0 && boundary {
			switch c.tok {
			case "import":
				pos := c.pos
				c.next()
				if path, src, ok := StandardModule(c.tok); ok {
					c.next()
					c.expect(";")
					key := "builtin:" + path
					if !p.visited[key] {
						p.load(key, src)
					}
					continue
				}
				path, err := ImportPath(filename, c.tok)
				if err != nil {
					fail(c.pos, "%v", err)
				}
				c.next()
				c.expect(";")
				if p.active[path] {
					fail(pos, "import cycle through %q", path)
				}
				if !p.visited[path] {
					if len(p.active) >= 128 {
						fail(pos, "maximum import depth exceeded")
					}
					data, err := p.read(path)
					if err != nil {
						fail(pos, "cannot import %q: %v", path, err)
					}
					p.load(path, string(data))
				}
				continue
			case "macro", "defmacro", "keyword":
				if c.tok == "keyword" && c.tokens[c.cursor].tok == "!" {
					break
				}
				p.define(&c)
				continue
			}
		}
		switch c.tok {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		}
		boundary = c.tok == ";" || c.tok == ")"
		file = append(file, c.lexeme)
		c.next()
	}
	if depth != 0 {
		fail(c.pos, "unbalanced delimiters in %s", filename)
	}
	p.files = append(p.files, append(file, c.lexeme))
	delete(p.active, key)
	p.visited[key] = true
}
