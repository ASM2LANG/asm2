package compiler

import (
	"go/ast"
	"go/parser"
	goscanner "go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"text/scanner"
)

const inlineGo rune = -101

// Scan the body as one lexeme so asm2 comments, macros and delimiters
// cannot change the Go statements.
func (l *lexer) inlineBody() {
	// Go's scanner knows whether a quote occurs inside a comment, raw
	// string or rune. Only the empty-string token followed by a third
	// quote ends the inline block.
	start := l.pos.Offset + 3
	rest := l.source[start:]
	file := token.NewFileSet().AddFile("", -1, len(rest))
	var scan goscanner.Scanner
	scan.Init(file, rest, func(token.Position, string) {}, 0)
	for {
		pos, k, lit := scan.Scan()
		if k == token.EOF {
			fail(l.pos, "unterminated inline Go block")
		}
		end := file.Offset(pos)
		if k != token.STRING || lit != `""` || end+2 >= len(rest) || rest[end+2] != '"' {
			continue
		}
		for l.s.Pos().Offset < start+end+3 {
			if l.s.Next() == scanner.EOF {
				fail(l.pos, "unterminated inline Go block")
			}
		}
		l.kind = inlineGo
		l.tok = "\x00" + string(rest[:end])
		return
	}
}

// Scan placeholders as Go tokens. In particular, quoted text and comments
// containing {pkg}.Member must not trigger substitutions or imports.
func (c *compiler) placeholders(src string) string {
	type item struct {
		kind token.Token
		off  int
		lit  string
	}
	var scan goscanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(src))
	scan.Init(file, []byte(src), func(token.Position, string) {}, goscanner.ScanComments)
	var window [4]item
	var b strings.Builder
	last := 0
	for {
		pos, k, lit := scan.Scan()
		if k == token.EOF {
			break
		}
		copy(window[:], window[1:])
		window[3] = item{k, file.Offset(pos), lit}
		if k != token.PERIOD || window[0].kind != token.LBRACE || window[1].kind != token.IDENT || window[2].kind != token.RBRACE {
			continue
		}
		id := window[1].lit
		if window[0].off+len(id)+2 != window[3].off {
			continue
		}
		path := c.inlinePackage(id, true)
		b.WriteString(src[last:window[0].off])
		b.WriteString(c.goPackages.alias(path))
		last = window[3].off
	}
	return b.String() + src[last:]
}

func (c *compiler) inlinePackage(id string, required bool) string {
	path := c.goPackages.paths[id]
	if path == "" {
		lib, err := loadStandardLibrary()
		if err != nil {
			fail(c.start, "%v", err)
		}
		if slices.Contains(lib.paths, id) {
			path = id
		} else if choices := lib.short[id]; len(choices) == 1 {
			path = choices[0]
		}
	}
	if path != "" {
		c.goObject(path, "")
	} else if required {
		fail(c.start, "unknown or ambiguous package %q, declare an alias", id)
	}
	return path
}

// Go imports and asm2 aliases use one import table. Blanking the original
// declarations preserves line numbers for diagnostics in the remaining code.
func (c *compiler) inlineImports(raw string) string {
	const prefix = "package main\n"
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "inline.go", prefix+raw, parser.ImportsOnly)
	if err != nil {
		fail(c.start, "inline Go: %v", err)
	}
	if len(f.Imports) == 0 {
		return raw
	}
	if c.goPackages.paths == nil {
		c.goPackages.paths = map[string]string{}
	}
	for _, spec := range f.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		if !packagePath.MatchString(path) || path == "all" || path == "cmd" || path == "std" {
			fail(c.start, "invalid Go import %q", path)
		}
		c.goObject(path, "")
		var id string
		if spec.Name != nil {
			id = spec.Name.Name
		} else {
			pkg, err := c.goPackages.loader.Import(path)
			if err != nil {
				fail(c.start, "%v", err)
			}
			id = pkg.Name()
		}
		if id == "_" || id == "." {
			c.goPackages.lines = append(c.goPackages.lines, "import "+id+" "+strconv.Quote(path))
			continue
		}
		if prev := c.goPackages.paths[id]; prev != "" && prev != path {
			fail(c.start, "conflicting package alias %q", id)
		}
		c.goPackages.paths[id] = path
	}
	data := []byte(raw)
	for _, decl := range f.Decls {
		from, to := fs.Position(decl.Pos()).Offset-len(prefix), fs.Position(decl.End()).Offset-len(prefix)
		if to < len(data) && data[to] == ';' {
			to++
		}
		for i := from; i < to; i++ {
			if data[i] != '\n' {
				data[i] = ' '
			}
		}
	}
	return string(data)
}

func (c *compiler) inline(raw string, inFunction bool) {
	raw = strings.TrimPrefix(raw, "\x00")
	c.expect(",")
	declare := c.take("declare")
	if !declare {
		c.expect("run")
	}
	c.expect(";")
	if declare && inFunction {
		fail(c.start, "Go declarations must be at top level")
	}
	raw = c.placeholders(c.inlineImports(raw))
	prefix, suffix := "package main\nfunc snippet(){\n", "\n}"
	if declare {
		prefix, suffix = "package main\n", ""
	}
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "inline.go", prefix+raw+suffix, 0)
	pos := c.start
	if err != nil {
		if list, ok := err.(goscanner.ErrorList); ok && len(list) > 0 {
			pos.Line += max(0, list[0].Pos.Line-1-strings.Count(prefix, "\n"))
			pos.Column = list[0].Pos.Column
			fail(pos, "inline Go: %s", list[0].Msg)
		}
		fail(pos, "inline Go: %v", err)
	}
	var root ast.Node = file
	if !declare {
		if len(file.Decls) != 1 || fs.Position(file.Decls[0].End()).Offset != len(prefix)+len(raw)+len(suffix) {
			fail(pos, "expected Go statements inside the block")
		}
		root = file.Decls[0].(*ast.FuncDecl).Body
	}
	skip := map[*ast.Ident]bool{}
	packages := map[*ast.Ident]bool{}
	var out strings.Builder
	start := 0
	ast.Inspect(root, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.SelectorExpr:
			skip[n.Sel] = true
			if base, ok := n.X.(*ast.Ident); ok {
				packages[base] = true
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok {
				skip[key] = true
			}
		case *ast.Ident:
			if n.Obj != nil || skip[n] || n == file.Name {
				return true
			}
			repl := ""
			if !declare && c.symbols[n.Name] != "" {
				repl = c.params[n.Name]
				if repl == "" {
					repl = name(n.Name)
				}
			} else if packages[n] && !strings.HasPrefix(n.Name, "asmGo") {
				if path := c.inlinePackage(n.Name, false); path != "" {
					repl = c.goPackages.alias(path)
				}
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
	for _, line := range strings.Split(out.String(), "\n") {
		if declare {
			c.defs = append(c.defs, line)
			c.defPos = append(c.defPos, c.start)
		} else {
			c.emit(line)
		}
		c.start.Line++
		c.start.Column = 1
	}
}
