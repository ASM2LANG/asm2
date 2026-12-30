package compiler

import (
	"regexp"
	"strings"
	"text/scanner"
)

// Type registers live in a separate namespace from data registers.
type typeRegisters struct {
	names  []string
	bounds map[string]string
}

const integerTypes = "~int|~int8|~int16|~int32|~int64|~uint|~uint8|~uint16|~uint32|~uint64|~uintptr"
const numberTypes = integerTypes + "|~float32|~float64"

var constraints = map[string]string{
	"any": "any", "comparable": "comparable", "integer": integerTypes, "number": numberTypes, "ordered": numberTypes + "|~string",
}

func (r typeRegisters) declaration() string {
	if len(r.names) == 0 {
		return ""
	}
	var decl []string
	for _, id := range r.names {
		decl = append(decl, id+" "+constraints[r.bounds[id]])
	}
	return "[" + strings.Join(decl, ",") + "]"
}

func (c *compiler) registers() (typeRegisters, string) {
	var r typeRegisters
	if c.tok != "[" || c.cursor >= len(c.tokens) || c.tokens[c.cursor].tok != "%" {
		return r, ""
	}
	c.next()
	r.bounds = map[string]string{}
	for {
		c.expect("%")
		id := "asmType_" + c.ident()
		if r.bounds[id] != "" {
			fail(c.start, "duplicate type register %s", id)
		}
		bound := "any"
		if c.take(":") {
			bound = c.ident()
		}
		if constraints[bound] == "" {
			fail(c.start, "unknown constraint %q", bound)
		}
		r.names = append(r.names, id)
		r.bounds[id] = bound
		if c.take("]") {
			break
		}
		c.expect(",")
	}
	return r, r.declaration()
}
func (c *compiler) typeArguments() []string {
	c.expect("[")
	var args []string
	for {
		args = append(args, c.fieldType())
		if c.take("]") {
			return args
		}
		c.expect(",")
	}
}

var registerName = regexp.MustCompile(`\basmType_[a-zA-Z0-9_\pL\pN]+`)

func (r typeRegisters) bind(args []string, p scanner.Position) func(string) string {
	if len(args) != len(r.names) {
		fail(p, "expected %d type arguments, got %d", len(r.names), len(args))
	}
	m := map[string]string{}
	for i, n := range r.names {
		m[n] = args[i]
	}
	return func(s string) string {
		return registerName.ReplaceAllStringFunc(s, func(id string) string {
			if t := m[id]; t != "" {
				return t
			}
			return id
		})
	}
}
func (c *compiler) constructionType(n string) string {
	base := name(n)
	r := c.genericStructs[base]
	if len(r.names) == 0 {
		return base
	}
	return c.specialize(base, c.typeArguments())
}

func (c *compiler) specialize(base string, args []string) string {
	replace := c.genericStructs[base].bind(args, c.start)
	specialized := base + "[" + strings.Join(args, ",") + "]"
	if c.structs[specialized] == nil {
		fields := map[string]string{}
		for k, t := range c.structs[base] {
			fields[k] = replace(t)
			// A field may itself be a specialized construction. Register its
			// substituted schema too, so chained field access stays typed.
			if nested, ok := c.specializations[t]; ok {
				types := make([]string, len(nested.args))
				for i, arg := range nested.args {
					types[i] = replace(arg)
				}
				c.specialize(nested.base, types)
			}
		}
		c.structs[specialized] = fields
		c.specializations[specialized] = structInstance{base, args}
	}
	return specialized
}

type structInstance struct {
	base string
	args []string
}
