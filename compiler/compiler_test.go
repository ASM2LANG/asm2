package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeclarations(t *testing.T) {
	src := `var x, 10; — a variable
const z, “string”;
var (a, .false; b, -1.11;)
const (bool, TRUE; y, FALSE;)
var func, x;`
	out, err := compiler.Compile("decl.asm2", src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"var x int = 10", `const z string = "string"`, `var a asmAtom = asmAtom("false")`, "var b float64 = -1.11", "const asm_bool bool = true", "const y bool = false", "var asm_func int = x"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{
		"var x, 1", "var x, missing;", "var x, TRUE; mov x, .false;",
		"var x, 1; var x, 2;", "const x, 1; add x, 2;",
		"var x, [1, TRUE];", "var xs, [1]; print xs[1];",
		"enum E(A;) var e, E.B;", "enum E(A;) var e, E.A; mov e, \"A\";",
		"construction C(x, Atom;) var a, C{x: \"x\"};",
		"var a, 2; div a, 0;", "const a, [1];", "var z, “oops;",
	} {
		t.Run(src, func(t *testing.T) {
			out, err := compiler.Compile("bad.asm2", "// header\n"+src)
			if err == nil || out != nil || !strings.HasPrefix(err.Error(), "bad.asm2:2:") {
				t.Fatalf("unexpected result %s %v", out, err)
			}
		})
	}
}

func TestPrograms(t *testing.T) {
	cases := map[string]string{
		"control": "5! = 120\n",
		"hello":   "20 string string atom 1.11 sds false true\n",
		"robot":   "{scout Moving [12 -2]}\nIdle [12 3]\n",
		"math":    "5\n",
	}
	for n, want := range cases {
		t.Run(n, func(t *testing.T) {
			src := []byte("var x, 0; mov x, 7; sub x, 2; mul x, 4; div x, 4; print x;")
			if n != "math" {
				data, err := os.ReadFile("../examples/" + n + ".asm2")
				if err != nil {
					t.Fatal(err)
				}
				src = data
			}
			runProgram(t, n, string(src), want)
		})
	}
}

func runProgram(t *testing.T, n, src, want string) {
	t.Helper()
	out, err := compiler.Compile(n, src)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(path, out, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command("go", "run", path).CombinedOutput()
	if err != nil || string(got) != want {
		t.Fatalf("got %q, %v, want %q", got, err, want)
	}
}

func TestRecursiveCalls(t *testing.T) {
	runProgram(t, "recursive", `
 var results, [0,0];
 call results[1], sum(10);
 print results;
 fn sum[int n] -> int (
    cmp n, 0;
    je done;
    var prev, n;
    sub prev, 1;
    var total, 0;
    call total, sum(prev);
    add total, n;
    push ret, total;
    ret;
 done:
    push ret, 0;
 )`, "[0 55]\n")
}

func TestBranches(t *testing.T) {
	runProgram(t, "branches", `
 jmp start;
 var skipped, 9;
 start:
 print skipped;
 cmp 1, 2; je bad; jl less;
 bad: print "bad"; ret;
 less: cmp 1.5, 1.5; jne bad; jge equal;
 jmp bad;
 equal: cmp "b", "a"; jle bad; jg more;
 jmp bad;
 more: cmp .ready, .done; jne next;
 jmp bad;
 next: cmp TRUE, TRUE; je end;
 jmp bad;
 end: print "ok";
 `, "0\nok\n")
}

func TestGoCallsAndShadowing(t *testing.T) {
	runProgram(t, "external", `
 fn create[int x, string y] -> string (
    var x, “string”;
    var y, 720;
    call_from_go x, "strings".ToUpper(x);
    push ret, x;
    call_from_go "fmt".Println(y);
 )
 var result, "";
 call result, create(1, "test");
 print result;
 `, "720\nSTRING\n")
}

func TestFlowErrors(t *testing.T) {
	for src, want := range map[string]string{
		"jmp missing;":                    "unknown label",
		"here: here:":                     "duplicate label",
		"fn f[] (here:) jmp here;":        "unknown label",
		"je done; done:":                  "must follow cmp",
		"cmp TRUE, 1; je done; done:":     "matching types",
		"cmp TRUE, FALSE; jl done; done:": "cannot order",
		"cmp 1, 2;":                       "conditional jump",
		"fn f[] -> int ()":                "must set",
		"fn f[string y] -> string (var y, 720; push ret, y;)": "return type",
		"fn f[] () fn f[] ()":                      "duplicate function",
		"fn f[int x] () call f();":                 "expects 1",
		"fn f[int x] () call f(1.0);":              "argument 1",
		"fn f[] -> int (push ret, 1;) call f();":   "destination",
		"fn f[] (print x;) var x, 3;":              "unknown variable",
		"call missing();":                          "unknown function",
		"push ret, 1;":                             "requires a function",
		`call_from_go "strings".ToUpper(1);`:       "cannot use",
		`call_from_go "strings".NoSuchFunction();`: "unknown exported",
	} {
		t.Run(src, func(t *testing.T) {
			_, err := compiler.Compile("check.asm2", "\n"+src)
			if err == nil || !strings.HasPrefix(err.Error(), "check.asm2:2:") || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected %q, got %v", want, err)
			}
		})
	}
}

func TestGoInitializers(t *testing.T) {
	runProgram(t, "initializers", `
    var point, call_from_go "image".Pt(1, 2);
    var size, call_from_go "strings".Count("abb", "b");
    var checksum, call_from_go "math".Float32bits(0.0);
    add checksum, size;
    jmp done;
 done:
    print point, checksum;
 `, "(1,2) 2\n")
	for _, src := range []string{
		`var bad, call_from_go "fmt".Println(1);`,
		`var bad, call_from_go "runtime".Gosched();`,
	} {
		if _, err := compiler.Compile("results", src); err == nil || !strings.Contains(err.Error(), "exactly one result") {
			t.Fatalf("unexpected diagnostic %v", err)
		}
	}
}

func TestGapRushLogic(t *testing.T) {
	src, err := os.ReadFile("../examples/gap_rush.asm2")
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the actual game logic without linking raylib or opening a window.
	logic, _, ok := strings.Cut(string(src), "fn ship[")
	if !ok {
		t.Fatal("missing ship renderer")
	}
	runProgram(t, "gap_rush", logic+`
    var x, 0;
    call x, steer(50, TRUE, FALSE);
    print x;
    call x, steer(748, FALSE, TRUE);
    print x;
    call x, steer(400, TRUE, TRUE);
    print x;
    var hit, FALSE;
    call hit, collision(316, 480, 400, 100);
    print hit;
    call hit, collision(315, 480, 400, 100);
    print hit;
    call hit, collision(485, 480, 400, 100);
    print hit;
    call hit, collision(100, 452, 400, 100);
    print hit;
    call hit, collision(100, 512, 400, 100);
    print hit;
 `, "48\n752\n400\nfalse\ntrue\ntrue\nfalse\nfalse\n")
}
