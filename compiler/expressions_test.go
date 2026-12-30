package compiler_test

import (
	"asm2/lang/compiler"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestNestedInstructions(t *testing.T) {
	runProgram(t, "expr.asm2", `
 import "std/list";
 import "std/math";
 import "std/text";
 keyword twice, [%dst,%v] (var %dst, add(%v,%v);)
 var count,0;
 closure bump[] -> int (add count,1;push ret,count;)
 say twice(bump()),count;
 say and(FALSE,eq(bump(),0)),or(TRUE,gt(bump(),0)),count;
 var v,sub(20,mul(div(9,3),add(2,1)));
 mul v,add(1,2);
 say v,not(ne(3,3)),le(1,2),ge(2,3),lt(2,3);
 say twice(twice(3)),call scale[int](add(1,3)),scale(mul(2,3));
 fn scale[%T:number][%T x] -> %T (push ret, add(x,x);)
 var xs,[3,2,1];
 say mean(take(sorted(xs),2)), sorted(xs)[sub(len(xs),1)],xs;
 match eq(1,1) (case TRUE (say upper(trim(" ok "));))
 collect ys, x in xs,cmp and(gt(x,1),lt(x,4)),je TRUE -> add square(x), mul(2,x);
 fold total, x in ys, 0 -> add(total,sub(x,1));
 say ys,total;
 `, "2 1\nfalse true 1\n33 true true false true\n12 8 12\n1.5 3 [3 2 1]\nOK\n[15 8] 21\n")
}

func TestListComposition(t *testing.T) {
	runProgram(t, "lists.asm2", `
 import "std/list";
 var a,[3,1,3,2,4];
 say sublist(a,-2,3),takelast(a,2),stride(a,2),chunked(a,2);
 say rotate(a,-1),rotate(rotate(a,2),-2),zip(a,[0,1]);
 say distinct(a),union(a,[2,5]),intersection(a,[2,3]),difference(a,[3,4]);
 say subset([2,1],a),positions(a,3),a;
 say rotate(indices(0),1),stride(a,0),chunked(a,-1),sublist(a,4,1);
 `, "[3 1 3] [2 4] [3 3 4] [[3 1] [3 2] [4]]\n[4 3 1 3 2] [3 1 3 2 4] [[3 0] [1 1]]\n[3 1 2 4] [3 1 2 4 5] [3 2] [1 2]\ntrue [0 2] [3 1 3 2 4]\n[] [] [] []\n")
}

func TestMathComposition(t *testing.T) {
	runProgram(t, "math.asm2", `
 import "std/math";
 say dot([1,2],[3,4]),dot([1],[1,2]),magnitude([3,4]),rms([2]),hypot(5,12);
 say distance(1,1,4,5),percent(1,4),remap(3,2,4,0,10),smoothstep(0,10,5);
 say factorial(-1),factorial(0),factorial(5),fibonacci(10),isprime(49),primes(20);
 `, "11 NaN 5 2 13\n5 25 5 0.5\n-1 1 120 55 false [2 3 5 7 11 13 17 19]\n")
}

func TestTextComposition(t *testing.T) {
	runProgram(t, "text.asm2", `
 import "std/text";
 say equalfold("Hello","HELLO"), wordcount("  a  b "),before("a:b:c",":"),after("a:b:c",":");
 say cleanlines(" a \r\n \nb "),numberlines("a\nb");
 say indent("a\nb",2);
 say truncate("é字ok",2),initials("Émilie du Châtelet"),snakecase(" Hello  World "),kebabcase(" Red SKY ");
 `, "true 2 a b:c\n[a b] 1. a\n2. b\n  a\n  b\né字 ÉDC hello_world red-sky\n")
}

func TestExpressionErrors(t *testing.T) {
	for src, want := range map[string]string{
		`var x,add(1);`:                             "expects 2",
		`say sub(1,"bad");`:                         "matching types",
		`say and(1,2);`:                             "booleans",
		`fn noop[] () say noop();`:                  "no result",
		`keyword bad, [%dst] (say 123;) say bad();`: "first operand",
		`import "std/list"; say sorted(1,2);`:       "expects 1",
		`import "std/list"; say sorted([1,2]);
var x,mod(1.0,2.0);`: "expr.asm2:2:",
		`keyword recurse, [%dst] (var %dst,recurse();) say recurse();`: "nesting limit",
	} {
		if _, err := compiler.Compile("expr.asm2", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestNestedResults(t *testing.T) {
	runProgram(t, "result.asm2", `
 construction Box[%T](val,%T;)
 fn box[%T][%T x] -> Box[%T] (push ret,Box[%T]{val:x};)
 fn pair[int x] -> [2]int (push ret,[x,add(x,1)];)
 say box(add(2,3)).val,box[string]("hello").val;
 say pair(2)[0],slices.Max(pair(5));
 keyword trace, [%dst,%x] (say %x; var %dst,%x;)
 say add(trace(7),1);
 `, "5 hello\n2 6\n7\n8\n")
}

// Every exported library instruction should also work as an operand. Use the
// declarations themselves to keep this check in sync with the module list.
func TestLibraryExpressionParity(t *testing.T) {
	keywords := regexp.MustCompile(`(?m)^keyword (\w+), \[%dst, ([^\]]+)\]`)
	var src, want strings.Builder
	for _, module := range []string{"std/list", "std/math", "std/text"} {
		_, body, ok := compiler.StandardModule(strconv.Quote(module))
		if !ok {
			t.Fatal(module)
		}
		fmt.Fprintf(&src, "import %q;\n", module)
		samples := map[string]string{
			"src": "[3,1,3,4]", "xs": "[3,1,3,4]", "index": "1", "value": "3", "count": "2",
			"start": "1", "stop": "4", "lo": "1", "hi": "8", "x": "3", "n": "5", "limit": "10", "t": "0.5",
			"s": `" Test one\\nTwo "`, "sep": `" "`, "prefix": `" T"`, "suffix": `"o "`, "old": `"one"`, "new": `"1"`,
			"items": `["red","green"]`, "width": "4",
		}
		switch module {
		case "std/list":
			samples["left"], samples["right"] = "[1,2,2]", "[2,3,1]"
		case "std/text":
			samples["left"], samples["right"], samples["part"] = `"Test"`, `"test"`, `"one"`
		}
		for _, m := range keywords.FindAllStringSubmatch(body, -1) {
			name := m[1]
			var inputs []string
			for _, p := range strings.Split(m[2], ", ") {
				v := samples[strings.TrimPrefix(p, "%")]
				if v == "" {
					v = "2"
				}
				if name == "dot" {
					v = "[1,2,3]"
				}
				inputs = append(inputs, v)
			}
			args := strings.Join(inputs, ",")
			fmt.Fprintf(&src, "%s result_%s, %s;\nsay %q, eq(fmt.Sprint(result_%s), fmt.Sprint(%s(%s)));\n", name, name, args, name, name, name, args)
			fmt.Fprintln(&want, name, "true")
		}
	}
	runProgram(t, "parity.asm2", src.String(), want.String())
}
