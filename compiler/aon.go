// This file also supplies the standalone runtime embedded by fileops.go.
package compiler

import (
	asmFmt "fmt"
	asmOS "os"
	asmSort "sort"
	asmConv "strconv"
	asmStr "strings"
	asmScan "text/scanner"
)

type asmAtom string
type asmDocument struct {
	root any
	_    [0]func()
}
type asmParseError struct {
	pos asmScan.Position
	msg string
}

func (e *asmParseError) Error() string { return e.pos.String() + ": " + e.msg }

type asmParser struct {
	asmScan.Scanner
	kind  rune
	token string
}

func asmParse(file, text string) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*asmParseError); ok {
				result = nil
				err = e
			} else {
				panic(r)
			}
		}
	}()
	p := new(asmParser)
	p.Init(asmStr.NewReader(text))
	p.Filename = file
	p.Error = func(s *asmScan.Scanner, msg string) { panic(&asmParseError{s.Position, msg}) }
	p.next()
	result = p.value(0)
	if p.kind != asmScan.EOF {
		p.bad("unexpected trailing input")
	}
	return
}
func (p *asmParser) bad(msg string) { panic(&asmParseError{p.Position, msg}) }
func (p *asmParser) next()          { p.kind = p.Scan(); p.token = p.TokenText() }
func (p *asmParser) take(t string) bool {
	if p.token != t {
		return false
	}
	p.next()
	return true
}
func (p *asmParser) expect(t string) {
	if !p.take(t) {
		p.bad("expected " + t)
	}
}
func (p *asmParser) ident() string {
	if p.kind != asmScan.Ident {
		p.bad("expected identifier")
	}
	t := p.token
	p.next()
	return t
}
func (p *asmParser) quoted() string {
	s, err := asmConv.Unquote(p.token)
	if err != nil {
		p.bad("invalid string")
	}
	p.next()
	return s
}
func (p *asmParser) value(depth int) any {
	if depth > 128 {
		p.bad("AON nesting limit exceeded")
	}
	switch {
	case p.take("."):
		if !p.take("{") {
			return asmAtom(p.ident())
		}
		m := map[string]any{}
		for !p.take("}") {
			pos := p.Position
			var k string
			if p.kind == asmScan.String {
				k = p.quoted()
			} else {
				p.expect(".")
				k = p.ident()
			}
			if _, ok := m[k]; ok {
				panic(&asmParseError{pos, "duplicate key " + k})
			}
			p.expect("=")
			m[k] = p.value(depth + 1)
			if !p.take(",") {
				p.expect("}")
				break
			}
		}
		return m
	case p.take("["):
		a := []any{}
		for !p.take("]") {
			a = append(a, p.value(depth+1))
			if !p.take(",") {
				p.expect("]")
				break
			}
		}
		return a
	case p.take("TRUE"):
		return true
	case p.take("FALSE"):
		return false
	case p.take("nil"):
		return nil
	case p.kind == asmScan.String || p.kind == asmScan.RawString:
		return p.quoted()
	}
	sign := ""
	if p.take("-") {
		sign = "-"
	}
	switch p.kind {
	case asmScan.Int:
		n, e := asmConv.ParseInt(sign+p.token, 0, asmConv.IntSize)
		if e != nil {
			p.bad("invalid integer")
		}
		p.next()
		return int(n)
	case asmScan.Float:
		f, e := asmConv.ParseFloat(sign+p.token, 64)
		if e != nil {
			p.bad("invalid float")
		}
		p.next()
		return f
	}
	p.bad("expected AON value")
	return nil
}

func asmEncode(b *asmStr.Builder, x any, depth int) error {
	if depth > 128 {
		return asmFmt.Errorf("AON nesting limit exceeded")
	}
	switch v := x.(type) {
	case nil:
		b.WriteString("nil")
	case string:
		b.WriteString(asmConv.Quote(v))
	case asmAtom:
		b.WriteString("." + string(v))
	case bool:
		b.WriteString(asmStr.ToUpper(asmConv.FormatBool(v)))
	case int:
		b.WriteString(asmConv.Itoa(v))
	case float64:
		s := asmConv.FormatFloat(v, 'g', -1, 64)
		if s == "NaN" || s == "+Inf" || s == "-Inf" {
			return asmFmt.Errorf("non-finite AON float")
		}
		if !asmStr.ContainsAny(s, ".eE") {
			s += ".0"
		}
		b.WriteString(s)
	case []any:
		b.WriteString("[")
		for i, item := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			if err := asmEncode(b, item, depth+1); err != nil {
				return err
			}
		}
		b.WriteString("]")
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		asmSort.Strings(keys)
		b.WriteString(".{")
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(asmConv.Quote(k) + " = ")
			if err := asmEncode(b, v[k], depth+1); err != nil {
				return err
			}
		}
		b.WriteString("}")
	default:
		return asmFmt.Errorf("unsupported AON value %T", x)
	}
	return nil
}

func asmLookup(x any, path []any) (any, error) {
	for _, key := range path {
		switch k := key.(type) {
		case string:
			m, ok := x.(map[string]any)
			if !ok {
				return nil, asmFmt.Errorf("expected object at %q", k)
			}
			x, ok = m[k]
			if !ok {
				return nil, asmFmt.Errorf("missing key %q", k)
			}
		case int:
			a, ok := x.([]any)
			if !ok || k < 0 || k >= len(a) {
				return nil, asmFmt.Errorf("invalid array index %d", k)
			}
			x = a[k]
		}
	}
	return x, nil
}

func asmReadValue[T any](dst *T, x any) error {
	v, ok := x.(T)
	if !ok {
		return asmFmt.Errorf("expected %T, got %T", *dst, x)
	}
	*dst = v
	return nil
}

// Copy inserted subtrees so assigning a document into one of its
// descendants cannot create a cycle.
func asmCopy(x any, depth int) (any, error) {
	if depth > 128 {
		return nil, asmFmt.Errorf("AON nesting limit exceeded")
	}
	switch v := x.(type) {
	case []any:
		a := make([]any, len(v))
		for i, item := range v {
			child, err := asmCopy(item, depth+1)
			if err != nil {
				return nil, err
			}
			a[i] = child
		}
		return a, nil
	case map[string]any:
		m := make(map[string]any, len(v))
		for k, item := range v {
			child, err := asmCopy(item, depth+1)
			if err != nil {
				return nil, err
			}
			m[k] = child
		}
		return m, nil
	}
	return x, nil
}

func asmFile(op string, dst any, args ...any) error {
	switch op {
	case "readfile", "load", "parse":
		text, file := args[0].(string), "<text>"
		if op != "parse" {
			file = text
			data, err := asmOS.ReadFile(file)
			if err != nil {
				return err
			}
			text = string(data)
			if op == "readfile" {
				*dst.(*string) = text
				return nil
			}
		}
		x, err := asmParse(file, text)
		if err != nil {
			return err
		}
		dst.(*asmDocument).root = x
	case "split":
		parts := asmStr.Split(args[0].(string), args[1].(string))
		a := make([]any, len(parts))
		for i, s := range parts {
			a[i] = s
		}
		dst.(*asmDocument).root = a
	case "writefile":
		return asmOS.WriteFile(args[0].(string), []byte(args[1].(string)), 0644)
	case "save", "encode":
		var b asmStr.Builder
		if err := asmEncode(&b, args[len(args)-1].(asmDocument).root, 0); err != nil {
			return err
		}
		if op == "save" {
			return asmOS.WriteFile(args[0].(string), []byte(b.String()+"\n"), 0644)
		}
		*dst.(*string) = b.String()
	case "get", "countof":
		x, err := asmLookup(args[0].(asmDocument).root, args[1:])
		if err != nil {
			return err
		}
		if op == "countof" {
			switch v := x.(type) {
			case []any:
				*dst.(*int) = len(v)
			case map[string]any:
				*dst.(*int) = len(v)
			default:
				return asmFmt.Errorf("expected array or object")
			}
			return nil
		}
		switch d := dst.(type) {
		case *asmDocument:
			d.root = x
		case *int:
			return asmReadValue(d, x)
		case *float64:
			return asmReadValue(d, x)
		case *bool:
			return asmReadValue(d, x)
		case *asmAtom:
			return asmReadValue(d, x)
		case *string:
			return asmReadValue(d, x)
		}
	case "set":
		d := dst.(*asmDocument)
		x := args[0]
		if child, ok := x.(asmDocument); ok {
			var err error
			x, err = asmCopy(child.root, len(args)-1)
			if err != nil {
				return err
			}
		}
		if len(args) == 1 {
			d.root = x
			return nil
		}
		parent, err := asmLookup(d.root, args[1:len(args)-1])
		if err != nil {
			return err
		}
		switch k := args[len(args)-1].(type) {
		case string:
			m, ok := parent.(map[string]any)
			if !ok {
				return asmFmt.Errorf("expected object at %q", k)
			}
			m[k] = x
		case int:
			a, ok := parent.([]any)
			if !ok || k < 0 || k >= len(a) {
				return asmFmt.Errorf("invalid array index %d", k)
			}
			a[k] = x
		}
	}
	return nil
}

// Let a surrounding analysis pass return a failed document operation
// through try. Unhandled errors still terminate the generated program.
type asmFault struct{ error }

func asmReport() {
	switch r := recover().(type) {
	case nil:
		return
	case asmFault:
		asmFmt.Fprintln(asmOS.Stderr, r.error)
	case *asmParseError:
		asmFmt.Fprintln(asmOS.Stderr, r)
	default:
		panic(r)
	}
	asmOS.Exit(1)
}
func asmMust(err error) {
	if err != nil {
		panic(asmFault{err})
	}
}
