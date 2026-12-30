package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInkDiagnostics(t *testing.T) {
	for src, want := range map[string]string{
		`let n = "abc" + 1;`:                                  "expected string, got int",
		`if false { say missing; }`:                           "undefined variable",
		`let n = 0; n = true;`:                                "expected int, got bool",
		`let n = 2; let n = 1;`:                               "duplicate variable",
		`while 0 { say 1; }`:                                  "expected bool",
		`fn bad(x: int) -> int { return false; }`:             "expected int, got bool",
		`fn bad(x: int) -> int { if x > 0 { return x; } }`:    "without returning",
		`fn test() -> int { return 0; } say test(1);`:         "expects 0 arguments",
		`fn test(x: int) -> int { return x; } say test("1");`: "expected int, got string",
		`if true { let n = 1; } say n;`:                       "undefined variable",
		`say "unfinished;`:                                    "not terminated",
		`say 1`:                                               "expected",
		`return 1;`:                                           "outside function",
		`say 1.5 % 1.0;`:                                      "expected int",
		`repeat 2 { say 1;`:                                   "unexpected end",
	} {
		err := compiler.CheckInk("bad.ink", "say 0;\n"+src)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.HasPrefix(err.Error(), "bad.ink:2:") {
			t.Errorf("%s: %v", src, err)
		}
	}
}
func TestInlineAndTools(t *testing.T) {
	runProgram(t, "rules.asm2", `alias str, "strings";
token x, 10;
token say, "emit";
var t, Document{};
var p, Document{};
var n, 0;
var col, 0;
var line, 0;
var label, "test";
get n,x,"value";
get col,x,"column";
get line,x,"line";
print n,line,col;
"""
label = str.ToUpper(label)
fmt.Println(label)
""", run;
lex t,"emit\n  10;", "demo.lang", x,say;
ifparse .say,.x,at,t,0;then_do found;
print "wrong";
found:
get col,t,1,"column";
get line,t,1,"line";
print line,col;
staticly_analyze p,t;
var err,nil;
try err,lex t,"emit",x,x;
cmp err,nil;
je bad;
lex t,"say 1 + false;", "bad.ink";
try err,staticly_analyze p,t;
cmp err,nil;
je bad;
get n,p,"locals";
print n;
jmp done;
bad:
print "wrong";
done:
`, "10 2 7\nTEST\n2 3\n0\n")
	for src, want := range map[string]string{
		"var x,0;\n\"\"\"\nx = true\n\"\"\",run;": "bad.asm2:3:",
		"\"\"\"\nx :=\n\"\"\", run;":              "inline Go",
		"\"\"\"unclosed":                          "unterminated",
		"token x,Document{};":                     "scalar",
		"var p,Document{}; staticly_analyze p,1;": "expects asmDocument",
	} {
		_, err := compiler.Compile("bad.asm2", src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v for %s", err, src)
		}
	}
}
func TestInkMachine(t *testing.T) {
	entry := filepath.Join("..", "examples", "ink", "main.asm2")
	src, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	out, err := compiler.Compile(entry, string(src))
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	file := filepath.Join(d, "main.go")
	bin := filepath.Join(d, "ink.exe")
	if err := os.WriteFile(file, out, 0600); err != nil {
		t.Fatal(err)
	}
	if log, err := exec.Command("go", "build", "-o", bin, file).CombinedOutput(); err != nil {
		t.Fatalf("%s %v", log, err)
	}
	for _, tc := range []struct {
		src, want   string
		check, fail bool
	}{
		{`say sum(3,4); fn sum(a:int,b:int)->int { return a+b; }
 let x=0; repeat 2 { let x=4; while x>2 { say x; x=x-1; } } say x;
 say 2+3*4; say "a"+"b"; say !false; say -3.0/2.0; say 4%3;
 say "a"<"b"; say 5==3; say 2>=2; say 3!=4;`, "7\n4\n3\n4\n3\n0\n14\nab\ntrue\n-1.5\n1\ntrue\nfalse\ntrue\ntrue\n", false, false},
		{`say false && 1/0 == 1; say true || 2/0 == 1; if false {} else if true { say "ok"; }`, "false\ntrue\nok\n", false, false},
		{`say 1/0;`, "", true, false},
		{`say 1/0;`, "division by zero", false, true},
		{`say "must not run"; if false { say true + 1; }`, "expected bool", false, true},
		{`fn loop()->int { return loop(); } say loop();`, "stack limit", false, true},
	} {
		if err := os.WriteFile(filepath.Join(d, "test.ink"), []byte(tc.src), 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{"test.ink"}
		if tc.check {
			args = append([]string{"--check"}, args...)
		}
		cmd := exec.Command(bin, args...)
		cmd.Dir = d
		data, err := cmd.CombinedOutput()
		if (err != nil) != tc.fail || !tc.fail && string(data) != tc.want || tc.fail && (!strings.Contains(string(data), tc.want) || !strings.HasPrefix(string(data), "test.ink:1:")) {
			t.Errorf("got %q %v for %s", data, err, tc.src)
		}
	}
}
