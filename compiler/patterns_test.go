package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"strings"
	"testing"
)

func TestCollectionModules(t *testing.T) {
	data, err := os.ReadFile("../examples/collections.asm2")
	if err != nil {
		t.Fatal(err)
	}
	runProgram(t, "demo.asm2", string(data), "[3 1 3]\n[8 4]\n[1 9]\npair\ncomplete\nasm2 list demo\n")
	runProgram(t, "lib.asm2", `
 import "std/math"; import "std/math";
 import "std/list"; import "std/text";
 var a,[3,2,3];
 sorted b,a;
 squares c,b;
 square d,5;
 trim e," hi ";
 say a,b,c,d,e;
 `, "[3 2 3] [2 3 3] [4 9 9] 25 hi\n")
}

func TestCollectPatterns(t *testing.T) {
	runProgram(t, "collection.asm2", `
 var x,77;
 collect even,i in [1,2,3,4], cmp mod i,2, je 0 -> mul i,i;
 say even;
 collect a,x in [-1,0,1,2,3], jg 0, jl 3 -> div 8,x;
 collect b,x in a -> call double[int](x);
 collect empty,n in b, jl 0;
 say a,b,x;
 match empty (case [] (say "empty";) case _ (say "bad";))
 match [1,2] (
  case [1,2,3] (say "bad";)
  case [_, jle 2] (say "match";)
  case [1,2] (say "bad";)
 )
 construction Entry(tag,atom;data,[2]int;)
 var e,Entry{tag:.ok,data:[1,5]};
 match e (
  case {tag:.ok,data:[_,jg 4]} (say "ok";)
  case _ (say "bad";)
 )
 match .other (case .yes,.no (say "bad";) case _ (say "default";))
 repeat 2 (collect t,n in a -> add n,1; say t;)
 fn double[%T:number][%T arg] -> %T (add arg,arg;push ret,arg;)
 `, "[4 16]\n[8 4] [16 8] 77\nempty\nmatch\nok\ndefault\n[9 5]\n[9 5]\n")
}

func TestUserKeywords(t *testing.T) {
	runProgram(t, "instruction.asm2", `
 keyword pos, [%s] (collect %%p,%%i in %s, jg 0; say %%p;)
 keyword twice, [%v] (pos %v; pos %v;)
 keyword show, [%v] (say %v;)
 keyword tick, [] (say "tick";)
 var pos, [-1,2];
 construction A(data,[2]int;)
 var record,A{data:pos};
 twice record.data;
 match 1 (case 1 (pos [1,2]; tick; show .finished;))
 show strings.Repeat("x",2);
 `, "[2]\n[2]\n[1 2]\ntick\nfinished\nxx\n")
	out, err := compiler.CompileWithLoader("main.asm2", `import "custom.asm2"; msg "hello";`, func(string) ([]byte, error) {
		return []byte(`keyword msg, [%v] (say %v;)`), nil
	})
	if err != nil || !strings.Contains(string(out), "hello") {
		t.Fatalf("%s %v", out, err)
	}
}

func TestPatternErrors(t *testing.T) {
	for src, want := range map[string]string{
		`keyword say, [] ()`:              "cannot redefine",
		`keyword k, [%x] (say %y;)`:       "unknown keyword parameter",
		`keyword k, [%x] () k 1,2;`:       "expects 1 operands",
		`keyword k, [] (k;) k;`:           "recursive",
		`collect xs, x in 1;`:             "array or slice",
		`collect xs, x in [1], jg "bad";`: "pattern requires",
		`collect xs, x in [1]; say x;`:    "unknown variable",
		`match 1 (case "str" ())`:         "pattern requires",
		`match 1 (case _ () case 1 ())`:   "wildcard",
		`match 1 (case [] ())`:            "sequence pattern",
	} {
		if _, err := compiler.Compile("bad.asm2", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", src, err)
		}
	}
}
