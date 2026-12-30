package compiler_test

import (
	"asm2/lang/compiler"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnergyProject(t *testing.T) {
	entry := "../examples/energy/main.asm2"
	data, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	runProgram(t, entry, string(data), "75\n85\n100\n")
}

func TestImportGraph(t *testing.T) {
	files := map[string]string{
		"lib/left.asm2": `import "../base.asm2"; fn left[] -> int (push ret, 10;)`,
		"right.asm2":    `import "./base.asm2"; fn right[] -> int (push ret, 20;)`,
		"base.asm2":     `print "once";`,
	}
	reads := map[string]int{}
	out, err := compiler.CompileWithLoader("main.asm2", `import "lib/left.asm2"; import “right.asm2”; var x,0;call x,left();call x,right();`, func(name string) ([]byte, error) {
		name = filepath.ToSlash(name)
		reads[name]++
		if _, ok := files[name]; !ok {
			return nil, os.ErrNotExist
		}
		return []byte(files[name]), nil
	})
	if err != nil || reads["base.asm2"] != 1 || strings.Count(string(out), "once") != 1 {
		t.Fatalf("%s %v %v", out, reads, err)
	}
}

func TestMacroExpansion(t *testing.T) {
	runProgram(t, "macro.asm2", `
 var x, 0;
 var asmMacro1_tmp, "reserved by user";
 double!(x, [3, 4]);
 double!(x, [1, 2]);
 print x;
 macro double[dest, values] (
   var %%tmp, $values;
   add $dest, %%tmp[0];
   add $dest, %%tmp[1];
   print "$dest";
 )
 macro show[arg] (print $arg;)
 show!(strings.Repeat("hi", 2));
 `, "$dest\n$dest\n10\nhihi\n")
}

func TestProjectErrors(t *testing.T) {
	for _, tc := range []struct{ src, lib, want string }{
		{`import "lib.asm2";`, `import "main.asm2";`, "lib.asm2:1:1: import cycle"},
		{`import "lib.asm2";`, "// broken\nprint absent;", "lib.asm2:2:7:"},
		{`import "lib.asm2"; print 1;`, `print 2`, "lib.asm2:1:"},
		{`import "lib.asm2";`, "", "cannot import"},
		{`import "/invalid.go";`, "", "relative .asm2"},
		{`macro loop[] (loop!();) loop!();`, "", "recursive"},
		{`macro a[] (b!();) macro b[] (a!();) a!();`, "", "recursive"},
		{`macro a[x] (print $y;)`, "", "unknown macro parameter"},
		{`macro a[x] (print $x;) a!();`, "", "expects 1"},
		{`macro a[] () macro a[] ()`, "", "duplicate macro"},
		{`oops!();`, "", "unknown macro"},
		{`import "lib.asm2"; bad!(TRUE);`, `macro bad[x] (var %%y, 2; add %%y, $x;)`, "main.asm2:1:"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			_, err := compiler.CompileWithLoader("main.asm2", tc.src, func(path string) ([]byte, error) {
				if tc.lib == "" {
					return nil, os.ErrNotExist
				}
				return []byte(tc.lib), nil
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
