package lsp

import (
	"slices"
	"strings"
	"text/scanner"
	"unicode/utf16"
)

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}
type span struct {
	Start position `json:"start"`
	End   position `json:"end"`
}
type token struct {
	span
	text  string
	ident bool
}

func fromColumn(lines []string, line, col int) position {
	i := max(0, min(line-1, len(lines)-1))
	n := 0
	for _, r := range lines[i] {
		if col <= 1 {
			break
		}
		n += utf16.RuneLen(r)
		col--
	}
	return position{i, n}
}

// Keep indexing incomplete programs even when the compiler stops at a typo.
func tokens(text string) []token {
	// Advance through the source once, including skipped comments. Scanner
	// offsets are bytes, while LSP character positions count UTF-16 units.
	offset := 0
	pos := position{}
	advance := func(end int) position {
		for _, r := range text[offset:end] {
			if r == '\n' {
				pos.Line++
				pos.Character = 0
			} else {
				pos.Character += utf16.RuneLen(r)
			}
		}
		offset = end
		return pos
	}
	var ts []token
	var scan scanner.Scanner
	scan.Init(strings.NewReader(text))
	scan.Error = func(*scanner.Scanner, string) {}
	for k := scan.Scan(); k != scanner.EOF; k = scan.Scan() {
		s := scan.TokenText()
		if s == `""` && scan.Peek() == '"' {
			scan.Next()
			quotes := 0
			for r := scan.Next(); r != scanner.EOF; r = scan.Next() {
				if r == '"' {
					quotes++
				} else {
					quotes = 0
				}
				if quotes == 3 {
					break
				}
			}
			continue
		}
		if s == "—" || s == "-" && len(ts) > 0 && ts[len(ts)-1].text == ";" && scan.Peek() == ' ' {
			for r := scan.Next(); r != '\n' && r != scanner.EOF; r = scan.Next() {
			}
			continue
		}
		if s == "“" {
			for r := scan.Next(); r != '”' && r != '\n' && r != scanner.EOF; r = scan.Next() {
			}
		}
		if s == "“" {
			s = text[scan.Offset:scan.Pos().Offset]
		}
		start := advance(scan.Offset)
		ts = append(ts, token{span{start, advance(scan.Pos().Offset)}, s, k == scanner.Ident})
	}
	return ts
}

var help = map[string]string{
	"eq":               "eq(x, y)   True if x is equal to y.",
	"ne":               "ne(x, y)   True if x is different from y.",
	"gt":               "gt(x, y)   True if x is greater than y.",
	"ge":               "ge(x, y)   True if x is greater than or equal to y.",
	"lt":               "lt(x, y)   True if x is less than y.",
	"le":               "le(x, y)   True if x is less than or equal to y.",
	"and":              "and(a, b)   Evaluate b only if a is true.",
	"or":               "or(a, b)   Evaluate b only if a is false.",
	"not":              "not(value)   Negate a boolean.",
	"declare":          "Place triple-quoted Go declarations at package scope.",
	"ordered":          "%T: ordered   Integer, floating-point or string type register.",
	"number":           "%T: number   Integer or floating-point type register.",
	"integer":          "%T: integer   Integer type register.",
	"comparable":       "%T: comparable   Supports equality and inequality.",
	"any":              "%T: any   Unconstrained type register.",
	"token":            "token name, value;   Declare a positioned token rule.",
	"lex":              "lex tokens, source, filename, rule, ...;   Scan text with custom token rules.",
	"staticly_analyze": "staticly_analyze result, tokens, @parse, @check;   Chain Document passes. Omit passes for Ink.",
	"reject":           "reject token, message;   Stop analysis at the token location.",
	"mod":              "mod dst, a, b;   or   mod(a, b)   Integer remainder.",
	"fold":             "fold total, x in items, 0 -> add total, x;   Update one accumulator.",
	"range":            "range(n)   Iterate from 0 up to n, excluding n, in collect or fold.",
	"len":              "len(value)   Count elements or string bytes.",
	"collect":          "collect dst, x in items, jg 0 -> mul x, x;   Create a filtered slice.",
	"match":            "match value ( case 0 (...) case jg 0 (...) case _ (...) )",
	"case":             "case pattern, alternative ( instructions )",
	"keyword":          "keyword name, [%arg] ( ... )   Use %arg and %%local. Invoke with name operand;",
	"repeat":           "repeat count ( ... )   or   repeat count -> value;",
	"say":              "say value, ...;   Print a line.",
	"embed":            "embed \"say 42;\";   Insert literal asm2 instructions at compile time.",
	"run":              "Run the preceding triple-quoted Go block as compiled statements.",
	"tokenize":         "tokenize tokens, source, filename, operator, ...;   Scan into a Document. Filename and operators are optional.",
	"ifparse":          "ifparse pattern, at, tokens, index; then_do label;   Use in to search anywhere.",
	"then_do":          "then_do label;   Jump on a matching ifparse pattern.",
	"at":               "ifparse .word, at, tokens, index; then_do label;   Match at a zero-based index.",
	"in":               "ifparse .word, in, tokens, found; then_do label;   Optionally store the first matching index.",
	"defmacro":         "defmacro name[params] (quasiquote ... (unquote param) ...)",
	"Document":         "var doc, Document{};   An AON value, initially an empty object.",
	"try":              "try err, load doc, path;   Store file instruction errors in var err, nil;",
	"readfile":         "readfile text, path;",
	"writefile":        "writefile path, text;",
	"load":             "load doc, path;   Read and parse AON.",
	"save":             "save path, doc;   Write AON.",
	"parse":            "parse doc, text;   or   parse ifparse, pattern, is, in, source; then_do label;",
	"encode":           "encode text, doc;",
	"split":            "split doc, text, separator;",
	"get":              "get dest, doc, key, index, ...;",
	"set":              "set doc, value, key, index, ...;",
	"countof":          "countof dest, doc, key, ...;   Array length or object key count.",
	"import":           "import \"lib/file.asm2\";   Load a relative file once.",
	"macro":            "macro name[params] ( ... )   Use $param and %%local. Invoke with name!(args);",
	"fn":               "fn name[type param] -> type ( ... )",
	"closure":          "closure name[type param] -> type ( ... )  •  Capture enclosing bindings by reference.",
	"alias":            "alias local, \"package\";",
	"var":              "var name, value;   or   var [value, err], pkg.Func();",
	"const":            "const name, value;",
	"construction":     "construction Name ( field, Type; )",
	"enum":             "enum Name ( Member; )",
	"mov":              "mov dest, value;",
	"add":              "add dest, left, right;   add dest, value;   or   add(left, right)",
	"sub":              "sub dest, left, right;   sub dest, value;   or   sub(left, right)",
	"mul":              "mul dest, left, right;   mul dest, value;   or   mul(left, right)",
	"div":              "div dest, left, right;   div dest, value;   or   div(left, right)",
	"print":            "print value, ...;",
	"cmp":              "cmp left, right;   Follow with conditional jumps.",
	"jmp":              "jmp label;", "je": "je label;   Equal", "jne": "jne label;   Unequal",
	"jl": "jl label;   Less", "jle": "jle label;   Less or equal", "jg": "jg label;   Greater", "jge": "jge label;   Greater or equal",
	"call":         "call dest, name(args);   or   call name(args);",
	"call_from_go": "call_from_go \"package\".Function(args);",
	"push":         "push ret, value;   Set the return register.",
	"ret":          "ret;   Return now.",
	"TRUE":         "Boolean true", "FALSE": "Boolean false",
}

type symbol struct {
	token
	kind   int
	detail string
	scope  int
	uri    string
}
type block struct {
	parent, depth int
	isolated      bool
}

func index(ts []token) ([]symbol, []int, []block) {
	var syms []symbol
	scopes := make([]int, len(ts))
	blocks := []block{{parent: -1}}
	at := func(i int) string {
		if i < 0 || i >= len(ts) {
			return ""
		}
		return ts[i].text
	}
	depth, current, group := 0, 0, -1
	pending := map[int]int{}
	add := func(i, kind int, detail string, scope int) {
		if i < len(ts) && ts[i].ident {
			syms = append(syms, symbol{ts[i], kind, detail, scope, ""})
		}
	}
	for i, t := range ts {
		scopes[i] = current
		if child, ok := pending[i]; ok {
			current = child
		}
		switch t.text {
		case "collect", "fold":
			add(i+1, 13, t.text+" result "+at(i+1), current)
		case "fn", "closure", "macro", "defmacro", "keyword":
			start := i + 2
			if t.text == "keyword" {
				start++
			}
			if at(start) != "[" {
				continue
			}
			child := len(blocks)
			parent := current
			if t.text == "fn" {
				parent = 0
			}
			blocks = append(blocks, block{parent, depth + 1, t.text == "fn"})
			j := start + 1
			if t.text == "fn" && at(j) == "%" {
				for j < len(ts) && at(j) != "]" {
					if at(j) == "%" {
						add(j+1, 26, "type register %"+at(j+1), child)
					}
					j++
				}
				j += 2
			}
			brackets := 1
			for ; j < len(ts) && brackets > 0; j++ {
				if at(j) == "[" {
					brackets++
				}
				if at(j) == "]" {
					brackets--
				}
				if brackets == 1 && ts[j].ident && (at(j+1) == "," || at(j+1) == "]") {
					add(j, 13, "parameter "+at(j), child)
				}
			}
			for j < len(ts) && at(j) != "(" && at(j) != ";" {
				j++
			}
			if at(j) == "(" {
				pending[j] = child
			}
			var words []string
			for _, x := range ts[i:j] {
				words = append(words, x.text)
			}
			add(i+1, 12, strings.Join(words, " "), current)
		case "alias", "enum", "construction":
			add(i+1, map[string]int{"alias": 2, "enum": 10, "construction": 23}[t.text], t.text+" "+at(i+1), current)
		case "var", "const", "token":
			kind := 13
			if t.text == "const" {
				kind = 14
			}
			switch at(i + 1) {
			case "(":
				group = depth + 1
			case "[":
				for j := i + 2; j < len(ts) && at(j) != "]"; j++ {
					add(j, kind, t.text+" "+at(j), current)
				}
			default:
				add(i+1, kind, t.text+" "+at(i+1), current)
			}
		case "(":
			depth++
		case ")":
			if depth == group {
				group = -1
			}
			if current != 0 && depth == blocks[current].depth {
				current = blocks[current].parent
			}
			depth--
		default:
			if t.ident && at(i-1) == "%" && at(i-2) == "%" {
				if at(i+1) == ":" {
					add(i, 20, "macro label %%"+t.text, current)
				}
				if at(i-3) == "var" || at(i-3) == "const" {
					add(i, 13, "macro local %%"+t.text, current)
				}
				continue
			}
			if t.ident && at(i+1) == ":" && (i == 0 || at(i-1) == ";" || at(i-1) == "(" || at(i-1) == ")" || at(i-1) == ":") {
				add(i, 20, "label "+t.text, current)
			}
			if depth == group && (at(i-1) == "(" || at(i-1) == ";") && at(i+1) == "," {
				add(i, 13, "binding "+t.text, current)
			}
		}
	}
	return syms, scopes, blocks
}

func inspect(uri, text, method string, p position) any {
	return parseFile(uri, text).inspect(method, p, nil)
}

func (f *file) inspect(method string, p position, external []symbol) any {
	uri := f.uri
	ts, syms, scopes, blocks := f.tokens, f.syms, f.scopes, f.blocks
	scope := 0
	word := ""
	for i, t := range ts {
		if t.Start.Line > p.Line || t.Start.Line == p.Line && t.Start.Character > p.Character {
			break
		}
		scope = scopes[i]
		if t.Start.Line == p.Line && t.End.Character >= p.Character && t.ident {
			word = t.text
		}
	}
	location := func(s symbol) object {
		target := s.uri
		if target == "" {
			target = uri
		}
		return object{"uri": target, "range": s.span}
	}
	results := []object{}
	if method == "textDocument/documentSymbol" {
		for _, s := range syms {
			results = append(results, object{"name": s.text, "kind": s.kind, "location": location(s)})
		}
		return results
	}
	visible := map[string]symbol{}
	isolated := false
	for level := scope; level >= 0; level = blocks[level].parent {
		for _, s := range syms {
			if s.kind == 20 && level != scope {
				continue
			}
			if isolated && (s.kind == 13 || s.kind == 14 || strings.HasPrefix(s.detail, "closure ")) {
				continue
			}
			if s.scope != level {
				continue
			}
			if _, ok := visible[s.text]; !ok {
				visible[s.text] = s
			}
		}
		isolated = isolated || blocks[level].isolated
	}
	for _, s := range external {
		if s.kind == 20 && scope != 0 {
			continue
		}
		if isolated && (s.kind == 13 || s.kind == 14 || strings.HasPrefix(s.detail, "closure ")) {
			continue
		}
		if _, ok := visible[s.text]; !ok {
			visible[s.text] = s
		}
	}
	switch method {
	case "textDocument/definition", "resolve":
		if s, ok := visible[word]; ok {
			if method == "resolve" {
				if s.uri == "" {
					s.uri = uri
				}
				return s
			}
			return location(s)
		}
	case "textDocument/hover":
		detail := help[word]
		if s, ok := visible[word]; ok {
			detail = s.detail
		}
		if detail != "" {
			return object{"contents": object{"kind": "plaintext", "value": detail}}
		}
	case "textDocument/completion":
		for w, d := range help {
			results = append(results, object{"label": w, "kind": 14, "detail": d})
		}
		for _, w := range strings.Fields("int string bool float atom byte rune error void Integer String Bool Float Atom") {
			results = append(results, object{"label": w, "kind": 7})
		}
		for _, s := range visible {
			kind := 6
			if s.kind == 12 {
				kind = 3
			}
			results = append(results, object{"label": s.text, "kind": kind, "detail": s.detail})
		}
		slices.SortFunc(results, func(a, b object) int { return strings.Compare(a["label"].(string), b["label"].(string)) })
		return results
	}
	return nil
}
