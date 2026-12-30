package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWordParsing(t *testing.T) {
	runProgram(t, "words.asm2", `
    var pos, -1;
    var source, "extra xylophone \"x\" // x\n  x === 42";
    parse ifparse, "x", is, in, "extra xylophone \"x\" // x"; then_do, wrong;
    parse ifparse, "x", is, in, source, pos; then_do, Token;
    jmp wrong;
 Token:
    print pos;
    var tokens, Document{};
    tokenize tokens, source, "test.ink", "==", "===";
    var n, 0;
    countof n, tokens;
    var line, 0;
    var col, 0;
    get line, tokens, pos, "line";
    get col, tokens, pos, "column";
    print n, line, col;
    ifparse .word, "===", .integer, .eof, at, tokens, pos; then_do number;
    jmp wrong;
 number:
    set tokens, .keyword, pos, "kind";
    ifparse .keyword, .symbol, .any, in, tokens; then_do custom;
    jmp wrong;
 custom:
    ifparse .word, at, tokens, -1; then_do wrong;
    ifparse .any, at, tokens, 6; then_do wrong;
    ifparse .eof, at, tokens, 7; then_do wrong;
    ifparse "missing", in, tokens, pos; then_do wrong;
    print pos;
    tokenize tokens, "αβ 2.5 + \"a b\"";
    ifparse "αβ", .float, "+", .string, .eof, at, tokens, 0; then_do value;
    jmp wrong;
 value:
    var word, "";
    get word, tokens, 3, "value";
    print word;
    var err, nil;
    try err, tokenize tokens, "\"unclosed", "bad.ink";
    cmp err, nil;
    je wrong;
    get word, tokens, 0, "text";
    print word;
    try err, tokenize tokens, "", "bad.ink", "keyword";
    cmp err, nil;
    je wrong;
    tokenize tokens, "";
    ifparse .eof, at, tokens, 0; then_do done;
 wrong:
    print "bad match";
 done:
 `, "3\n7 2 3\n3\na b\nαβ\n")
}

func TestWordErrors(t *testing.T) {
	for src, part := range map[string]string{
		`ifparse 2, in, "hi"; then_do found; found:`:           "token text",
		`ifparse "hi", in, TRUE; then_do found; found:`:        "token document",
		`ifparse "hi", at, "hi", FALSE; then_do found; found:`: "integer index",
		`ifparse "hi", in, "hi"; then_do absent;`:              "unknown label",
		`ifparse "hi", in, "hi";`:                              "then_do",
		`then_do out;`:                                         "must follow",
		`var t,Document{}; tokenize t, "hi", 2;`:               "expects string",
	} {
		_, err := compiler.Compile("bad.asm2", src)
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestInkInterpreter(t *testing.T) {
	path := filepath.Join("..", "examples", "ink")
	src, err := os.ReadFile(filepath.Join(path, "main.asm2"))
	if err != nil {
		t.Fatal(err)
	}
	runProgramInDir(t, filepath.Join(path, "main.asm2"), string(src), "Hello from Ink!\n1\n2\n6\n24\n120\nOdd score\n45\n3\ntrue\ntick\ntick\ntick\n"+strings.Repeat("hell yah\n", 8), path)
}
