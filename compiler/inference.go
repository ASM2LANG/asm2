package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"text/scanner"
)

// Use the same Go checker and importer as the final program. A small function
// with typed parameters lets Go infer even dependent type arguments (S ~[]E)
// without evaluating arguments or relying on their source variable names.
func (c *compiler) infer(target string, args []value, declarations ...string) types.Instance {
	var params, names []string
	for i, v := range args {
		n := fmt.Sprintf("asmArg%d", i)
		params = append(params, n+" "+v.typ)
		names = append(names, n)
	}
	lines := []string{"package main"}
	lines = append(lines, c.goPackages.lines...)
	lines = append(lines, "type asmAtom string; type asmDocument struct{ root any; _ [0]func() }")
	lines = append(lines, c.typeDefs...)
	lines = append(lines, declarations...)
	lines = append(lines, "func asmInfer"+c.types.declaration()+"("+strings.Join(params, ",")+") { "+target+"("+strings.Join(names, ",")+") }")
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "infer.go", strings.Join(lines, "\n"), 0)
	if err != nil {
		fail(c.start, "cannot infer Go call: %v", err)
	}
	info := &types.Info{Instances: map[*ast.Ident]types.Instance{}}
	config := types.Config{Importer: c.goPackages.loader, DisableUnusedImportCheck: true}
	if _, err = config.Check("main", fs, []*ast.File{file}, info); err != nil {
		if e, ok := err.(types.Error); ok {
			fail(c.start, "cannot infer Go call: %s", e.Msg)
		}
		fail(c.start, "cannot infer Go call: %v", err)
	}
	for _, inst := range info.Instances {
		if _, ok := inst.Type.(*types.Signature); ok {
			return inst
		}
	}
	fail(c.start, "cannot infer type arguments for %s", target)
	return types.Instance{}
}

// Fixed arrays can back Go slices, including generic parameters constrained
// to a slice. Leave unconstrained arguments as arrays.
func acceptsSlice(t types.Type) bool {
	switch x := t.(type) {
	case *types.Slice:
		return true
	case *types.TypeParam:
		return acceptsSlice(x.Constraint().Underlying())
	case *types.Interface:
		for i := 0; i < x.NumEmbeddeds(); i++ {
			if acceptsSlice(x.EmbeddedType(i)) {
				return true
			}
		}
	case *types.Union:
		for i := 0; i < x.Len(); i++ {
			if !acceptsSlice(x.Term(i).Type()) {
				return false
			}
		}
		return x.Len() > 0
	}
	return false
}

func (c *compiler) lookupCallable(n string, p scanner.Position) (string, signature) {
	if sig, ok := c.closures[n]; ok {
		return name(n), sig
	}
	sig, ok := c.functions[n]
	if !ok {
		// Only forward references need a header lookup. Use the same scanner and
		// parameter parser so comments, quoted strings and types follow asm2 rules.
		scan := &compiler{scope: newScope(), genericStructs: c.genericStructs, specializations: c.specializations, structs: c.structs, enums: c.enums, goPackages: c.goPackages, start: p}
		scan.tokens = c.project.output
		scan.next()
		for scan.kind != scanner.EOF {
			if !scan.take("fn") {
				scan.next()
				continue
			}
			if scan.tok != n {
				continue
			}
			scan.next()
			if scan.tok == "[" {
				_, sig = scan.functionHeader(n)
				ok = true
				break
			}
		}
	}
	if !ok {
		fail(p, "unknown callback or function %q", n)
	}
	return "asmFn_" + n, sig
}

func (c *compiler) callback(n string, p scanner.Position) value {
	target, sig := c.lookupCallable(n, p)
	if len(sig.registers.names) > 0 {
		args := c.typeArguments()
		replace := sig.registers.bind(args, p)
		target += "[" + strings.Join(args, ",") + "]"
		return value{target, replace(sig.goType())}
	}
	return value{target, sig.goType()}
}
