package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranspileInk(t *testing.T) {
	src := `say twice(4) + twice(5);
 fn twice(n: int) -> int { return n * 2; }
 fn factorial(n: int) -> int {
  if n <= 1 { return 1; } else { return n * factorial(n - 1); }
 }
 say factorial(6);
 fn test(x: bool, y: bool) -> bool { return x && y || !x; }
 say test(false, true);
 say false && 1 / 0 == 1;
 say true || 1 / 0 == 1;
 let count = 3;
 repeat count { say count; count = count - 1; }
 while count < 2 { count = count + 1; }
 say count;
 say 9 % 4;
 say 1.25 * -2.0;
 say "a" + "b";
 say "a" < "b";
 say "x\"; say 123; //";
 fn greet() -> string { return "hello"; }
 say greet();
 `
	code, err := compiler.TranspileInk("source.ink", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fn inkF", "call r", "mul ", "jmp "} {
		if !strings.Contains(string(code), want) {
			t.Errorf("missing %s", want)
		}
	}
	runProgram(t, "lowered.asm2", string(code), "18\n720\ntrue\nfalse\ntrue\n3\n2\n1\n2\n1\n-2.5\nab\ntrue\nx\"; say 123; //\nhello\n")
	if _, err = compiler.TranspileInk("bad.ink", `say "bad" + 1;`); err == nil || !strings.Contains(err.Error(), "bad.ink:1:") {
		t.Fatalf("invalid input: %v", err)
	}
}

func TestGenerics(t *testing.T) {
	runProgram(t, "generics.asm2", `
 construction Pair[%A,%B](first,%A; second,%B;)
 construction Box[%T](pair,Pair[%T,string];)
 fn unwrap[%T][Box[%T] box] -> %T (push ret,box.pair.first;)
 fn peak[%T:ordered][[2]%T items] -> %T (var m,slices.Max(items);push ret,m;)
 fn left[%T,%U][Pair[%T,%U] pair] -> %T (push ret,pair.first;)
 fn twice[%N:number][%N x] -> %N (add x,x;push ret,x;)
 fn largest[%T:ordered][%T a,%T b] -> %T (
   push ret,a;cmp a,b;jge done;push ret,b;done:
 )
 var p,Pair[int,string]{first:21,second:"test"};
 var n,0;
 call n,left(p);
 call n,twice[int](n);
 var f,1.5;call f,twice(f);
 var s,"";call s,largest("a","b");
 var box,Box[int]{pair:p};
 call n,unwrap(box);
 call n,peak([n,42]);
 say n,f,s;
 `, "42 3 b\n")
	for _, src := range []string{
		`fn f[%T:number][%T a] -> %T (push ret,a;) var s,""; call s,f("bad");`,
		`fn f[%T][%T a] -> %T (add a,a;push ret,a;)`,
		`fn f[%T,%T][] ()`, `fn f[%T:bogus][] ()`, `fn f[%Z a]()`,
		`fn f[%T][] () call f[int,string]();`,
	} {
		if _, err := compiler.Compile("invalid.asm2", src); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

func TestInlineGoDeclarations(t *testing.T) {
	runProgram(t, "inline.asm2", `
 alias words, "strings";
 """
 import (
    j "encoding/json"
    "sync"
 )
 type Box[T any] struct { V T }
 func (b Box[T]) Value() T { return b.V }
 func upper(s string) string { return {words}.ToUpper(s) }
 """, declare;
 var text, "ink";
 """
 // {missing}.Print is a comment
 data, err := j.Marshal(Box[string]{upper(text)}.Value())
 if err != nil { panic(err) }
 var group sync.WaitGroup
 ch := make(chan string, 1)
 group.Add(1)
 go func() { defer group.Done(); ch <- string(data) }()
 """, run;
 """
 group.Wait()
 select { case text = <-ch: default: panic("missing") }
 {fmt}.Println("{words}.ToUpper", text, math.Sqrt(9))
 """, run;
 `, "{words}.ToUpper \"INK\" 3\n")
}

func TestRayguiExample(t *testing.T) {
	path := filepath.Join("..", "examples", "raygui.asm2")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = compiler.Compile(path, string(src)); err != nil {
		t.Fatal(err)
	}
}
