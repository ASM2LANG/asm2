package compiler_test

import (
	"asm2/lang/compiler"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckAON(t *testing.T) {
	if err := compiler.CheckAON("ok.aon", `/* config */ .{ .key = [nil, TRUE, FALSE, -1.0, .tag, 0xFA,], "escaped key" = "a\nb", } // end`); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{`.{.x=1,"x"=2}`, `[1 2]`, `[1,,]`, `1 TRUE`, `.{.x=}`, `"bad\z"`, `1e9999`, strings.Repeat("[", 130)} {
		err := compiler.CheckAON("bad.aon", "\n"+input)
		if err == nil || !strings.HasPrefix(err.Error(), "bad.aon:2:") {
			t.Errorf("%q: %v", input, err)
		}
	}
}
func TestDataCommands(t *testing.T) {
	runProgram(t, "data.asm2", fmt.Sprintf(`
 var path, %q;
 var d, Document{};
 var text, "";
 var err, nil;
 var n, 0;
 var mode, .none;
 var f, 0.0;
 var flag, FALSE;
 writefile path, "one|two|three";
 readfile text,path;
 split d,text,"|";
 countof n,d;
 get text,d,1;
 print n,text;
 parse d,".{.items=[.play, 2.0, TRUE, nil]}";
 set d,5,"lives";
 save path,d;
 parse d,"nil";
 load d,path;
 get mode,d,"items",0;
 get f,d,"items",1;
 get flag,d,"items",2;
 get n,d,"lives";
 print mode,f,flag,n;
 try err, get n,d,"items",0;
 cmp err,nil;
 jne caught;
 print "unexpected success";
 caught:
 try err, parse d,"[";
 try err, set d,0,"items",-1;
 encode text,d;
 print n,text;
 try err,load d,path;
 print err;
 `, filepath.Join(t.TempDir(), "data.aon")), "3 two\nplay 2 true 5\n5 .{\"items\" = [.play, 2.0, TRUE, nil], \"lives\" = 5}\n<nil>\n")
}
func TestMacroForms(t *testing.T) {
	runProgram(t, "forms.asm2", `
 defmacro scale[x,n] (if (equal n 2)
  (quasiquote add (unquote x), (unquote x);)
  (quasiquote mul (unquote x), (unquote n);))
 defmacro twice[body] (repeat 2 (quasiquote (splice body)))
 defmacro show[a] (concat (quote print) (first (rest a)) (quote ;))
 defmacro local[x] (quasiquote var %%item,(unquote x);print %%item;)
 macro bump[x] (add $x,1;)
 var n,2;
 scale!(n,2);
 scale!(n,3);
 twice!((bump!(n);));
 show!(ignored n);
 local!(n);
 local!(7);
 `, "14\n14\n7\n")
}
func TestDataAndMacroDiagnostics(t *testing.T) {
	for _, src := range []string{
		`var d,Document{}; load d,1;`, `var d,Document{}; get d,d,TRUE;`,
		`var x,0;try x, readfile x,"path";`, `var n,0;parse n,"1";`,
		`defmacro f[] (repeat 999999999 (quote print 1;)) f!();`,
		`defmacro f[] (if 1 (quote) (quote)) f!();`,
		`defmacro f[] (quasiquote (unquote missing)) f!();`,
		`defmacro f[] (first (quote)) f!();`,
		`defmacro f[] (quasiquote (splice 1)) f!();`,
	} {
		if _, err := compiler.Compile("bad.asm2", src); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}
