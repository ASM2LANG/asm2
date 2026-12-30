package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPassPipeline(t *testing.T) {
	const source = `
 var stream,Document{};
 var plan,Document{};
 var err,nil;
 var limit,3;
 closure check[Document tree] -> Document (
    var value,"";
    get value,tree,"text";
    cmp value,"big";
    jne accept;
    reject tree,"too big";
 accept:
    set tree,limit,"limit";
    push ret,tree;
 )
 fn parseRow[Document input] -> Document (
    var t,Document{};
    get t,input,1;
    ifparse "!",.word,.eof,at,input,0; then_do parsed;
    reject t,"expected !word";
 parsed:
    set t,"changed","value";
    push ret,t;
 )
 lex stream,"!small","test.row";
 staticly_analyze plan,stream,@parseRow,@check;
 var n,0;
 var word,"";
 get n,plan,"limit";
 get word,stream,1,"value";
 say n,word;
 lex stream,"!big","test.row";
 try err, staticly_analyze plan,stream,@parseRow,@check;
 say err;
 get word,plan,"text";
 say word;
 lex stream,"?no","test.row";
 try err,staticly_analyze plan,stream,@parseRow;
 say err;
 `
	code, err := compiler.Compile("custom.asm2", source)
	if err != nil || strings.Contains(string(code), "asmInkParse") {
		t.Fatalf("generic program should compile independently of Ink: %v", err)
	}
	runProgram(t, "custom.asm2", source, "3 small\ntest.row:1:2: too big\nsmall\ntest.row:1:2: expected !word\n")
}
func TestEmbedAndRepeat(t *testing.T) {
	runProgram(t, "repeat.asm2", `
 macro step[x] (add $x,1;)
 var x,0;
 var n,2;
 repeat n (
    mov n,0;
    embed """
    repeat 2 (step!(x);)
    """;
 )
 embed "say x;";
 repeat 1 (var inner, 5;)
 say inner;
 repeat -2 -> "bad";
 repeat 0 (say 7;)
 repeat 2 -> .ok;
 `, "4\n5\nok\nok\n")
	for src, want := range map[string]string{
		`repeat "hi" (say 1;)`:           "integer count",
		`var code,"say 1;"; embed code;`: "literal",
		`embed "add x,1;";`:              "unknown variable",
		`fn bad[int n]->int(push ret,n;) var t,Document{}; staticly_analyze t,t,@bad;`: "analysis pass",
		`reject "bad","message";`: "token Document",
	} {
		_, err := compiler.Compile("bad.asm2", src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v for %s", err, src)
		}
	}
}
func TestChant(t *testing.T) {
	dir := filepath.Join("..", "examples", "chant")
	path := filepath.Join(dir, "main.asm2")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	runProgramInDir(t, path, string(src), strings.Repeat("Hello from Chant!\n", 3), dir)
}
