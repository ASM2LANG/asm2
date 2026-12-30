// Shared with generated programs through go:embed in words.go.
package compiler

import (
	asmLexFmt "fmt"
	asmLexConv "strconv"
	asmLexStr "strings"
	asmLexScan "text/scanner"
)

// BEGIN WORD RUNTIME
// Keep the original spelling alongside the decoded string. The parser can
// then distinguish a keyword from a string containing that keyword.
func asmTokenize(dst *asmDocument, text string, options ...string) error {
	var scan asmLexScan.Scanner
	scan.Init(asmLexStr.NewReader(text))
	scan.Mode = asmLexScan.GoTokens &^ asmLexScan.ScanChars
	scan.Filename = "<text>"
	if len(options) > 0 {
		scan.Filename = options[0]
		options = options[1:]
	}
	for _, op := range options {
		if len(op) < 2 || asmLexStr.HasPrefix(op, "//") || asmLexStr.HasPrefix(op, "/*") || asmLexStr.Trim(op, "!#$%&()*+,-./:;<=>?@[\\]^{|}~") != "" {
			return asmLexFmt.Errorf("invalid punctuation operator %q", op)
		}
	}
	var scanErr error
	scan.Error = func(s *asmLexScan.Scanner, msg string) {
		if scanErr == nil {
			scanErr = &asmParseError{s.Position, msg}
		}
	}
	tokens := []any{}
	for {
		k := scan.Scan()
		if scanErr != nil {
			return scanErr
		}
		pos := scan.Position
		raw := scan.TokenText()
		kind := asmAtom("symbol")
		switch k {
		case asmLexScan.EOF:
			kind = "eof"
		case asmLexScan.Ident:
			kind = "word"
		case asmLexScan.Int:
			kind = "integer"
		case asmLexScan.Float:
			kind = "float"
		case asmLexScan.String, asmLexScan.RawString:
			kind = "string"
		default:
			// Match the longest custom operator without crossing whitespace.
			size := len(raw)
			for _, op := range options {
				if len(op) > len(raw) && asmLexStr.HasPrefix(text[pos.Offset:], op) {
					raw = op
				}
			}
			for i := size; i < len(raw); i++ {
				scan.Next()
			}
		}
		value := raw
		if kind == "string" {
			decoded, err := asmLexConv.Unquote(raw)
			if err != nil {
				return asmLexFmt.Errorf("%s: %w", pos, err)
			}
			value = decoded
		}
		tokens = append(tokens, map[string]any{
			"file": scan.Filename, "kind": kind, "text": raw, "value": value, "line": pos.Line, "column": pos.Column, "offset": pos.Offset,
		})
		if k == asmLexScan.EOF {
			break
		}
	}
	dst.root = tokens
	return nil
}

// at >= 0 tests a single position. A search can also return its first index.
func asmMatches(source any, search bool, at int, found *int, pattern ...any) bool {
	var doc asmDocument
	switch src := source.(type) {
	case string:
		asmMust(asmTokenize(&doc, src))
	case asmDocument:
		doc = src
	}
	tokens, _ := doc.root.([]any)
	last := len(tokens) - len(pattern)
	if at < 0 || at > last {
		return false
	}
	if !search {
		last = at
	}
next:
	for i := at; i <= last; i++ {
		for j, part := range pattern {
			token, ok := tokens[i+j].(map[string]any)
			if !ok {
				continue next
			}
			kind, ok := token["kind"].(asmAtom)
			if !ok {
				continue next
			}
			switch want := part.(type) {
			case string:
				if kind == "eof" || token["text"] != want {
					continue next
				}
			case asmAtom:
				if want == "any" {
					if kind == "eof" {
						continue next
					}
				} else if want != kind {
					continue next
				}
			}
		}
		if found != nil {
			*found = i
		}
		return true
	}
	return false
}

func asmCustomToken(name string, value any, file string, line, column, offset int) asmDocument {
	return asmDocument{root: map[string]any{"name": name, "kind": asmAtom(name), "value": value, "text": asmLexFmt.Sprint(value), "file": file, "line": line, "column": column, "offset": offset}}
}

func asmLex(dst *asmDocument, source string, options ...any) error {
	file := "<text>"
	if len(options) > 0 {
		if f, ok := options[0].(string); ok {
			file = f
			options = options[1:]
		}
	}
	operators := []string{file, "==", "!=", "<=", ">=", "->", "&&", "||"}
	rules := map[string]map[string]any{}
	for _, opt := range options {
		if op, ok := opt.(string); ok {
			operators = append(operators, op)
			continue
		}
		doc, ok := opt.(asmDocument)
		rule, _ := doc.root.(map[string]any)
		text, _ := rule["text"].(string)
		kind, _ := rule["kind"].(asmAtom)
		if !ok || text == "" || kind == "" || kind == "eof" || kind == "any" {
			return asmLexFmt.Errorf("invalid token rule")
		}
		if rules[text] != nil {
			return asmLexFmt.Errorf("duplicate rule for %q", text)
		}
		rules[text] = rule
		if len(text) > 1 && asmLexStr.Trim(text, "!#$%&()*+,-./:;<=>?@[\\]^{|}~") == "" {
			operators = append(operators, text)
		}
	}
	var stream asmDocument
	for spelling := range rules {
		if err := asmTokenize(&stream, spelling, operators...); err != nil {
			return err
		}
		words := stream.root.([]any)
		if len(words) != 2 || words[0].(map[string]any)["text"] != spelling {
			return asmLexFmt.Errorf("token rule %q must match one lexeme", spelling)
		}
	}
	if err := asmTokenize(&stream, source, operators...); err != nil {
		return err
	}
	for _, raw := range stream.root.([]any) {
		t := raw.(map[string]any)
		if def := rules[t["text"].(string)]; def != nil {
			t["base"] = t["kind"]
			t["kind"] = def["kind"]
			t["name"] = def["name"]
			t["value"] = def["value"]
		}
	}
	*dst = stream
	return nil
}

// Analysis passes receive an isolated token stream. Only publish the last
// result on success. A rejected input points at the offending source token.
func asmAnalyze(dst *asmDocument, source asmDocument, passes ...func(asmDocument) asmDocument) (err error) {
	defer func() {
		if r := recover(); r != nil {
			switch d := r.(type) {
			case *asmParseError:
				err = d
			case asmFault:
				err = d.error
			default:
				panic(r)
			}
		}
	}()
	rows, ok := source.root.([]any)
	if !ok || len(rows) == 0 {
		return asmLexFmt.Errorf("expected a lex token stream")
	}
	for i, row := range rows {
		m, _ := row.(map[string]any)
		text, tok := m["text"].(string)
		kind, _ := m["kind"].(asmAtom)
		line, _ := m["line"].(int)
		column, _ := m["column"].(int)
		if !tok || kind == "" || line < 1 || column < 1 || (kind == "eof") != (i == len(rows)-1) || (text == "") != (kind == "eof") {
			return asmLexFmt.Errorf("invalid token at index %d", i)
		}
	}
	root, err := asmCopy(source.root, 0)
	if err != nil {
		return err
	}
	value := asmDocument{root: root}
	for _, pass := range passes {
		if pass == nil {
			return asmLexFmt.Errorf("uninitialized analysis pass")
		}
		value = pass(value)
	}
	*dst = value
	return nil
}
func asmReject(token asmDocument, message string) {
	m, _ := token.root.(map[string]any)
	file, _ := m["file"].(string)
	line, _ := m["line"].(int)
	col, _ := m["column"].(int)
	if file == "" {
		file = "<text>"
	}
	panic(&asmParseError{asmLexScan.Position{Filename: file, Line: line, Column: col}, message})
}
