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

// Legacy call_from_go also accepts standard package names.
func (c *compiler) goCall() {
	prefix := ""
	if c.kind == scanner.Ident && c.symbols[c.tok] != "" {
		prefix = c.reference().code + " = "
		c.expect(",")
	}
	code, _ := c.goInvocation(c.goTarget())
	c.expect(";")
	c.emit(prefix + code)
}

func (c *compiler) goTarget() (string, string) {
	if c.kind == scanner.Ident {
		return c.goMember(c.ident())
	}
	path := c.packagePath()
	c.expect(".")
	return path, c.ident()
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

func (c *compiler) goValue(path, n string) value {
	if c.tok != "(" {
		obj := c.goObject(path, n)
		switch obj.(type) {
		case *types.Const, *types.Var:
			if !obj.Exported() {
				fail(c.start, "unexported Go value %s.%s", path, n)
			}
			return c.goResult(c.goPackages.alias(path)+"."+n, types.Default(obj.Type()))
		default:
			fail(c.start, "expected a Go value or call for %s.%s", path, n)
		}
	}
	code, sig := c.goInvocation(path, n)
	if sig.Results().Len() != 1 {
		fail(c.start, "Go initializer requires exactly one result")
	}
	if sig.TypeParams().Len() > 0 {
		fail(c.start, "generic Go initializers are unsupported")
	}
	return c.goResult(code, sig.Results().At(0).Type())
}

func (c *compiler) goResult(code string, t types.Type) value {
	if b, ok := t.(*types.Basic); ok {
		if b.Info()&types.IsInteger != 0 && b.Kind() != types.Int {
			return value{"int(" + code + ")", "int"}
		}
		if b.Kind() == types.Float32 {
			return value{"float64(" + code + ")", "float64"}
		}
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

func (c *compiler) goObject(path, n string) types.Object {
	g := &c.goPackages
	if g.loader == nil {
		g.loader = importer.ForCompiler(token.NewFileSet(), "gc", exportData)
		g.aliases = map[string]string{}
	}
	pkg, err := g.loader.Import(path)
	if err != nil {
		fail(c.start, "cannot import %q: %v", path, err)
	}
	return pkg.Scope().Lookup(n)
}

func (c *compiler) goInvocation(path, n string) (string, *types.Signature) {
	args := c.arguments()
	fn, ok := c.goObject(path, n).(*types.Func)
	if !ok || !fn.Exported() {
		fail(c.start, "unknown exported Go function %s.%s", path, n)
	}
	alias := c.goPackages.alias(path)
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

// Bind a Go result tuple with a single call. Keep temporary result variables
// inside a block so jumps can skip the call without crossing declarations.
func (c *compiler) goResults() {
	var names []string
	seen := map[string]bool{}
	for {
		p := c.pos
		n := c.fresh()
		if seen[n] {
			fail(p, "duplicate result name %q", n)
		}
		seen[n] = true
		names = append(names, n)
		if c.take("]") {
			break
		}
		c.expect(",")
	}
	c.expect(",")
	code, sig := c.goInvocation(c.goTarget())
	c.expect(";")
	if sig.TypeParams().Len() != 0 {
		fail(c.start, "generic Go initializers are unsupported")
	}
	if sig.Results().Len() != len(names) {
		fail(c.start, "Go call returns %d results, got %d destinations", sig.Results().Len(), len(names))
	}
	var temps, assignments []string
	for i, n := range names {
		temp := fmt.Sprintf("asmResult%d", i)
		temps = append(temps, temp)
		v := c.goResult(temp, sig.Results().At(i).Type())
		c.symbols[n] = v.typ
		decl := "var " + name(n) + " " + v.typ
		c.locals = append(c.locals, local{len(c.body), decl, ""})
		c.emit(decl)
		c.emit("_ = " + name(n))
		assignments = append(assignments, name(n)+" = "+v.code)
	}
	c.emit("{")
	c.emit(strings.Join(temps, ",") + " := " + code)
	for _, line := range assignments {
		c.emit(line)
	}
	c.emit("}")
}
