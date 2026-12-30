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
		"hello": "20 string string atom 1.11 sds false true\n",
		"robot": "{scout Moving [12 -2]}\nIdle [12 3]\n",
		"math":  "5\n",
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
			out, err := compiler.Compile(n, string(src))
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
		})
	}
}
