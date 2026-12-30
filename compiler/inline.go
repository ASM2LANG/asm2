package compiler

import (
	"go/ast"
	"go/parser"
	goscanner "go/scanner"
	"go/token"
	"strings"
	"text/scanner"
)

const inlineGo rune = -101

// Scan the body as one lexeme so asm2 comments, macros and delimiters
// cannot change the Go statements.
func (l *lexer) inlineBody() {
	l.s.Next()
	var b strings.Builder
	quotes := 0
	for {
		r := l.s.Next()
		if r == scanner.EOF {
			fail(l.pos, "unterminated inline Go block")
		}
		if r == '"' {
			quotes++
			if quotes == 3 {
				break
			}
			continue
		}
		for ; quotes > 0; quotes-- {
			b.WriteByte('"')
		}
		b.WriteRune(r)
	}
	l.kind = inlineGo
	l.tok = "\x00" + b.String()
}

func (c *compiler) inline(raw string) {
	raw = strings.TrimPrefix(raw, "\x00")
	c.expect(",")
	c.expect("run")
	c.expect(";")
	const prefix = "package main\nfunc snippet(){\n"
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "inline.go", prefix+raw+"\n}", 0)
	pos := c.start
	if err != nil {
		if list, ok := err.(goscanner.ErrorList); ok && len(list) > 0 {
			pos.Line += max(0, list[0].Pos.Line-3)
			pos.Column = list[0].Pos.Column
			fail(pos, "inline Go: %s", list[0].Msg)
		}
		fail(pos, "inline Go: %v", err)
	}
	if len(file.Decls) != 1 || fs.Position(file.Decls[0].End()).Offset != len(prefix)+len(raw)+2 {
		fail(pos, "expected Go statements inside the block")
	}
	// Reuse the compiler's Go import aliases and parameter names. Locals
	// declared within the snippet shadow outer variables normally.
	skip := map[*ast.Ident]bool{}
	var out strings.Builder
	start := 0
	ast.Inspect(file.Decls[0].(*ast.FuncDecl).Body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.SelectorExpr:
			skip[n.Sel] = true
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok {
				skip[key] = true
			}
		case *ast.Ident:
			if n.Obj != nil || skip[n] {
				return true
			}
			repl := ""
			if c.symbols[n.Name] != "" {
				repl = c.params[n.Name]
				if repl == "" {
					repl = name(n.Name)
				}
			} else if path := c.goPackages.paths[n.Name]; path != "" || n.Name == "fmt" {
				if path == "" {
					path = "fmt"
				}
				c.goObject(path, "")
				repl = c.goPackages.alias(path)
			}
			if repl != "" && repl != n.Name {
				off := fs.Position(n.Pos()).Offset - len(prefix)
				out.WriteString(raw[start:off])
				out.WriteString(repl)
				start = off + len(n.Name)
			}
		}
		return true
	})
	out.WriteString(raw[start:])
	c.emit("{")
	for _, line := range strings.Split(out.String(), "\n") {
		c.emit(line)
		c.start.Line++
		c.start.Column = 1
	}
	c.emit("}")
}
