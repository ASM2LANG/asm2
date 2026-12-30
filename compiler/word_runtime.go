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
			scanErr = asmLexFmt.Errorf("%s: %s", s.Position, msg)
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
			"kind": kind, "text": raw, "value": value, "line": pos.Line, "column": pos.Column, "offset": pos.Offset,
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
