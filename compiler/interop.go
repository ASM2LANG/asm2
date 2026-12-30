package compiler

import (
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"text/scanner"
)

type goImports struct {
	loader  types.Importer
	paths   map[string]string // asm2 package name to import path
	aliases map[string]string
	lines   []string
}

var packagePath = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.~-]*(/[a-zA-Z0-9_][a-zA-Z0-9_.~-]*)*$`)

// Read export data from the caller's module, including its selected versions.
func exportData(path string) (io.ReadCloser, error) {
	cmd := exec.Command("go", "list", "-mod=readonly", "-export", "-f", "{{.Export}}", path)
	out, err := cmd.Output()
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("go list: %s", strings.TrimSpace(string(e.Stderr)))
	}
	if err != nil {
		return nil, err
	}
	return os.Open(strings.TrimSpace(string(out)))
}

func (c *compiler) goCall() {
	prefix := ""
	if c.kind == scanner.Ident && c.goPackages.paths[c.tok] == "" {
		prefix = c.reference().code + " = "
		c.expect(",")
	}
	code, _ := c.goInvocation(c.packagePath())
	c.emit(prefix + code)
}

// Go result types may belong to a package other than the one being called.
func (g *goImports) alias(path string) string {
	if g.aliases[path] == "" {
		alias := fmt.Sprintf("asmGo%d", len(g.lines))
		g.aliases[path] = alias
		g.lines = append(g.lines, "import "+alias+" "+strconv.Quote(path))
	}
	return g.aliases[path]
}

func (c *compiler) goInitializer(path string) value {
	code, sig := c.goInvocation(path)
	if sig.Results().Len() != 1 {
		fail(c.start, "Go initializer requires exactly one result")
	}
	t := sig.Results().At(0).Type()
	if b, ok := t.(*types.Basic); ok {
		if b.Info()&types.IsInteger != 0 && b.Kind() != types.Int {
			return value{"int(" + code + ")", "int"}
		}
		if b.Kind() == types.Float32 {
			return value{"float64(" + code + ")", "float64"}
		}
	}
	if sig.TypeParams().Len() > 0 {
		fail(c.start, "generic Go initializers are unsupported")
	}
	typ := types.TypeString(t, func(pkg *types.Package) string { return c.goPackages.alias(pkg.Path()) })
	return value{code, typ}
}

func (c *compiler) packageAlias() {
	n := c.fresh()
	c.expect(",")
	if c.kind != scanner.String {
		fail(c.pos, "expected quoted Go package path")
	}
	path := c.packagePath()
	c.expect(";")
	if c.goPackages.paths == nil {
		c.goPackages.paths = map[string]string{}
	}
	c.goPackages.paths[n] = path
}

func (c *compiler) packagePath() string {
	if c.kind == scanner.Ident {
		path := c.goPackages.paths[c.tok]
		if path == "" {
			fail(c.pos, "unknown package alias %q", c.tok)
		}
		c.next()
		return path
	}
	if c.kind != scanner.String {
		fail(c.pos, "expected quoted Go package path")
	}
	path, err := strconv.Unquote(c.tok)
	if err != nil || !packagePath.MatchString(path) || path == "all" || path == "std" || path == "cmd" {
		fail(c.pos, "invalid Go package path")
	}
	if path == "raylib" {
		path = "github.com/gen2brain/raylib-go/raylib"
	}
	c.next()
	return path
}

func (c *compiler) goInvocation(path string) (string, *types.Signature) {
	c.expect(".")
	n := c.ident()
	args := c.arguments()
	g := &c.goPackages
	if g.loader == nil {
		g.loader = importer.ForCompiler(token.NewFileSet(), "gc", exportData)
		g.aliases = map[string]string{}
	}
	pkg, err := g.loader.Import(path)
	if err != nil {
		fail(c.start, "cannot import %q: %v", path, err)
	}
	fn, ok := pkg.Scope().Lookup(n).(*types.Func)
	if !ok || !fn.Exported() {
		fail(c.start, "unknown exported Go function %s.%s", path, n)
	}
	alias := g.alias(path)
	sig := fn.Signature()
	var codes []string
	for i, arg := range args {
		code := arg.code
		params := sig.Params()
		var t types.Type
		if sig.Variadic() && i >= params.Len()-1 {
			t = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		} else if i < params.Len() {
			t = params.At(i).Type()
		}
		// Libraries such as raylib take fixed-width numbers for dimensions.
		if b, ok := t.(*types.Basic); ok && ((arg.typ == "int" && b.Info()&types.IsInteger != 0 && b.Kind() != types.Int) || (arg.typ == "float64" && b.Kind() == types.Float32)) {
			code = b.Name() + "(" + code + ")"
		}
		codes = append(codes, code)
	}
	return alias + "." + n + "(" + strings.Join(codes, ",") + ")", sig
}
