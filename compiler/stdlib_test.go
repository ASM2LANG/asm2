package compiler_test

import (
	"asm2/lang/compiler"
	"slices"
	"strings"
	"testing"
)

func TestStandardPackages(t *testing.T) {
	paths, err := compiler.StandardPackages()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fmt", "encoding/json", "math/rand", "net/http", "strconv", "strings"} {
		if !slices.Contains(paths, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "vendor/") || strings.Contains("/"+p+"/", "/internal/") {
			t.Errorf("non-public package %q", p)
		}
	}
}

func TestStandardLibrary(t *testing.T) {
	runProgram(t, "standard", `
 alias math, "strings";
 var strings, "abc";
 var message, math.ToUpper(strings);
 call message, std.strings.Repeat(message, 2);
 print message, std.math.Sqrt(16.0);
 call fmt.Println(filepath.Base("dir/file"), path.filepath.Ext("file.txt"));
 var [before, after, found], std.strings.Cut("a=b", "=");
 cmp found, FALSE;
 je done;
 fmt.Println(before, after);
 done:
 cmp .ready, .ready;
 jne failure;
 ret;
 failure: print "failed";
 `, "ABCABC 4\nfile .txt\na b\n")
}

func TestStandardLibraryImports(t *testing.T) {
	out, err := compiler.Compile("imports", `
  var value, math.rand.Intn(10);
  fmt.Println(os.DirFS("."));
  print value;
  fmt.Println(fmt.Sprint(value));
 `)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(out), `"fmt"`) != 1 || strings.Count(string(out), "import ") != 3 || strings.Contains(string(out), `"io/fs"`) || !strings.Contains(string(out), `"math/rand"`) {
		t.Fatalf("unexpected imports: %s", out)
	}
}

func TestStandardLibraryDiagnostics(t *testing.T) {
	for src, want := range map[string]string{
		`rand.Intn(4);`:                        "ambiguous package",
		`missing.Ping();`:                      "unknown standard package",
		`internal.abi.Noop();`:                 "unknown standard package",
		`var [x,y], strings.ToUpper("x");`:     "returns 1 results",
		`var [x,x], strconv.Atoi("1");`:        "duplicate result",
		`var x, 1; cmp x, nil; je done; done:`: "nil",
		`var x, math.Missing;`:                 "expected a Go value",
	} {
		t.Run(src, func(t *testing.T) {
			_, err := compiler.Compile("bad.asm2", "\n"+src)
			if err == nil || !strings.HasPrefix(err.Error(), "bad.asm2:2:") || !strings.Contains(err.Error(), want) {
				t.Fatalf("expected %q, got %v", want, err)
			}
		})
	}
}
