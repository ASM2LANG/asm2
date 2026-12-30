package compiler_test

import (
	"asm2/lang/compiler"
	"strings"
	"testing"
)

func TestClosures(t *testing.T) {
	runProgram(t, "nested", `
 fn total[int step] -> int (
   var n, 0;
   closure advance[] (
     closure inner[] (
       add n, step;
     )
     call inner();
   )
   call advance();
   add step, 1;
   call advance();
   push ret, n;
 )
 var result, 0;
 call result, total(2);
 print result;
 call result, total(5);
 print result;
 `, "5\n11\n")
}

func TestGenericArguments(t *testing.T) {
	runProgram(t, "generic", `
  alias seq, "slices";
  var zero, cmp.Or[int]();
  var numbers, [3,1,2];
  seq.Sort[[]int](numbers);
  var [idx,ok], seq.BinarySearch[[]int,int](numbers, 2);
  print zero, numbers, idx, ok;
  print cmp.Or[string]("", "hello");
 `, "0 [1 2 3] 1 true\nhello\n")
}

func TestClosureDiagnostics(t *testing.T) {
	for src, want := range map[string]string{
		`const x, 1; closure change[] (add x, 1;)`:       "cannot assign",
		`closure foo[] (var x, 1;) print x;`:             "unknown variable",
		`closure fail[] (jmp outer;) outer:`:             "unknown label",
		`closure inc[int n] (add n, 1;) call inc("no");`: "argument 1",
		`print cmp.Or[Missing]();`:                       "unknown type",
		`print strings.ToUpper[int]("x");`:               "not generic",
		`print cmp.Or[int,string]();`:                    "at most",
		`print slices.Max[[]bool]([TRUE]);`:              "cannot infer",
	} {
		t.Run(src, func(t *testing.T) {
			_, err := compiler.Compile("bad.asm2", src)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected %s, got %v", want, err)
			}
		})
	}
}
