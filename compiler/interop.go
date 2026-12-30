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
	dir     string
	loader  types.Importer
	known   map[string]types.Type // Go types available for method lookup
	paths   map[string]string     // asm2 package name to import path
	aliases map[string]string
	lines   []string
}

var packagePath = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.~-]*(/[a-zA-Z0-9_][a-zA-Z0-9_.~-]*)*$`)

// Read export data from the caller's module, including its selected versions.
func (g *goImports) exportData(path string) (io.ReadCloser, error) {
	cmd := exec.Command("go", "list", "-mod=readonly", "-export", "-f", "{{.Export}}", path)
	cmd.Dir = g.dir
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
	if c.tok != "(" && c.tok != "[" {
		obj := c.goObject(path, n)
		switch obj.(type) {
		case *types.TypeName:
			if _, ok := obj.Type().Underlying().(*types.Struct); !ok || !obj.Exported() {
				fail(c.start, "expected an exported Go struct, got %s.%s", path, n)
			}
			c.expect("{")
			c.expect("}")
			return c.goResult(c.goPackages.alias(path)+"."+n+"{}", obj.Type())
		case *types.Const, *types.Var:
			if !obj.Exported() {
				fail(c.start, "unexported Go value %s.%s", path, n)
			}
			return c.goResult(c.goPackages.alias(path)+"."+n, types.Default(obj.Type()))
		default:
			fail(c.start, "expected a Go value or call for %s.%s", path, n)
		}
	}
	return c.singleResult(c.goInvocation(path, n))
}

func (c *compiler) singleResult(code string, sig *types.Signature) value {
	if sig.Results().Len() != 1 {
		fail(c.start, "Go initializer requires exactly one result")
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
	return value{code, c.goTypeName(t)}
}

func (c *compiler) goTypeName(t types.Type) string {
	typ := types.TypeString(t, func(pkg *types.Package) string {
		if pkg.Path() == "main" {
			return ""
		}
		return c.goPackages.alias(pkg.Path())
	})
	if c.goPackages.known == nil {
		c.goPackages.known = map[string]types.Type{}
	}
	c.goPackages.known[typ] = t
	return typ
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
	if path == "raylib" || path == "raygui" {
		path = "github.com/gen2brain/raylib-go/" + path
	}
	c.next()
	return path
}

func (c *compiler) goObject(path, n string) types.Object {
	g := c.goPackages
	if g.loader == nil {
		g.loader = importer.ForCompiler(token.NewFileSet(), "gc", g.exportData)
		g.aliases = map[string]string{}
	}
	pkg, err := g.loader.Import(path)
	if err != nil {
		fail(c.start, "cannot import %q: %v", path, err)
	}
	return pkg.Scope().Lookup(n)
}

func (c *compiler) goInvocation(path, n string) (string, *types.Signature) {
	if c.tok == "." {
		receiver := c.goValue(path, n)
		c.expect(".")
		return c.method(receiver, c.ident())
	}
	var explicit []string
	if c.take("[") {
		for {
			explicit = append(explicit, c.fieldType())
			if c.take("]") {
				break
			}
			c.expect(",")
		}
	}
	args := c.arguments()
	fn, ok := c.goObject(path, n).(*types.Func)
	if !ok || !fn.Exported() {
		fail(c.start, "unknown exported Go function %s.%s", path, n)
	}
	target := c.goPackages.alias(path) + "." + n
	if len(explicit) > 0 {
		count := fn.Signature().TypeParams().Len()
		if count == 0 {
			fail(c.start, "%s.%s is not generic", path, n)
		}
		if len(explicit) > count {
			fail(c.start, "%s.%s accepts at most %d type arguments", path, n, count)
		}
		target += "[" + strings.Join(explicit, ",") + "]"
	}
	return c.invoke(target, fn.Signature(), args)
}

func (c *compiler) method(receiver value, member string) (string, *types.Signature) {
	t := c.goPackages.known[receiver.typ]
	if t == nil && receiver.typ == "error" {
		t = types.Universe.Lookup("error").Type()
	}
	if t == nil {
		fail(c.start, "unknown receiver type %s for method %s", receiver.typ, member)
	}
	obj, _, _ := types.LookupFieldOrMethod(t, true, nil, member)
	fn, ok := obj.(*types.Func)
	if !ok || !fn.Exported() {
		fail(c.start, "unknown exported method %s on %s", member, receiver.typ)
	}
	return c.invoke(receiver.code+"."+member, fn.Signature(), c.arguments())
}

func (c *compiler) invoke(target string, sig *types.Signature, args []value) (string, *types.Signature) {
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
		if strings.HasPrefix(arg.typ, "[") && !strings.HasPrefix(arg.typ, "[]") && acceptsSlice(t) {
			// Slice an addressable array in place. A literal needs a slice literal instead.
			end := strings.IndexByte(arg.typ, ']') + 1
			if strings.HasPrefix(code, arg.typ+"{") {
				code = "[]" + code[end:]
			} else if strings.HasSuffix(code, ")") {
				// A returned array needs addressable storage before it can be sliced.
				code = "func(a " + arg.typ + ") []" + arg.typ[end:] + " { return a[:] }(" + code + ")"
			} else {
				code += "[:]"
			}
			args[i].typ = "[]" + arg.typ[end:]
		}
		// Libraries such as raylib take fixed-width numbers for dimensions.
		if b, ok := t.(*types.Basic); ok && ((arg.typ == "int" && b.Info()&types.IsInteger != 0 && b.Kind() != types.Int) || (arg.typ == "float64" && b.Kind() == types.Float32)) {
			code = b.Name() + "(" + code + ")"
			args[i].typ = b.Name()
		}
		codes = append(codes, code)
	}
	if sig.TypeParams().Len() > 0 {
		sig = c.infer(target, args).Type.(*types.Signature)
	}
	code := target + "(" + strings.Join(codes, ",") + ")"
	if c.take(".") {
		return c.method(c.singleResult(code, sig), c.ident())
	}
	return code, sig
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
	var code string
	var sig *types.Signature
	if c.symbols[c.tok] != "" {
		receiver, member := c.refOrMethod(c.ident(), c.start)
		if member == "" {
			fail(c.start, "expected a method call")
		}
		code, sig = c.method(receiver, member)
	} else {
		code, sig = c.goInvocation(c.goTarget())
	}
	c.expect(";")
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
