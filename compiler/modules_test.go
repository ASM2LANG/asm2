package compiler_test

import (
	"asm2/lang/compiler"
	"strings"
	"testing"
)

func TestListLibrary(t *testing.T) {
	runProgram(t, "lists.asm2", `
import "std/list";
indices empty,0;
span a,-2,3;
indices ids,3;
length n,a;
contains found,a,0;
indexof idx,a,9;
reversed rev,a;
concat both,a,rev;
occurrences hits,both,-1;
sameitems same,a,rev;
issorted ordered,a;
without rest,ids,1;
take head,ids,2;
skip tail,ids,2;
insertat more,ids,1,5;
removeat fewer,ids,0;
take all,ids,20;
skip none,ids,20;
say empty,a,ids,n,found,idx,rev,hits,same,ordered;
say rest,head,tail,more,fewer,all,none;
appenditem back,ids,3;
prepend front,ids,-1;
firstof first,front,99;
lastof last,back,99;
lastof fallback,empty,99;
say ids,first,last,fallback;
`, "[] [-2 -1 0 1 2] [0 1 2] 5 true -1 [2 1 0 -1 -2] 2 false true\n[0 2] [0 1] [2] [0 5 1 2] [1 2] [0 1 2] []\n[0 1 2] -1 3 99\n")
}

func TestMathLibrary(t *testing.T) {
	runProgram(t, "math.asm2", `
 import "std/math";
 fn totalOf[%N:number][[2]%N data] -> %N (
     sum result,data;
     push ret,result;
 )
 var check,0.0;
 call check,totalOf([1.5,2.5]);
 say check;
 var a,[4,1,3,2];
 minimum lo,a;
 maximum hi,a;
 sum total,a;
 product prod,[1.5,2.0];
 mean avg,a;
 median mid,a;
 median odd,[4.0,1.0,2.0];
 variance v,a;
 stddev sd,[1,3];
 gcd g,-18,12;
 lcm l,12,-18;
 lcm zero,0,0;
 absval absolute,-3;
 absval f,-1.5;
 power p,3,2;
 sqrt root,16;
 round r,1.5;
 floor bot,1.5;
 ceil top,1.2;
 lerp x,2,6,0.25;
 say lo,hi,total,prod,avg,mid,odd,v,sd,a;
 say g,l,zero,absolute,f,p,root,r,bot,top,x;
 collect em,i in range(0);
 sum s,em;
 product m,em;
 mean avg0,em;
 median mid0,em;
 fold evens,i in range(6),0,cmp mod i,2,je 0 -> add evens,i;
 say s,m,avg0,mid0,evens;
 `, "4\n1 4 10 3 2.5 2.5 2 1.25 1 [4 1 3 2]\n6 36 0 3 1.5 9 4 2 1 2 3\n0 1 NaN NaN 6\n")
}

func TestTextLibrary(t *testing.T) {
	runProgram(t, "text.asm2", `
 import "std/text";
 lower a,"INK";
 upper b,a;
 hastext c,b,"N";
 startswith d,a,"in";
 endswith e,b,"k";
 stripprefix f,a,"in";
 stripsuffix g,a,"k";
 replaceall h,"abcabc","bc","!";
 counttext i,h,"!";
 findtext j,h,"?";
 splittext parts,"a::b",":";
 jointext joined,parts,".";
 repeattext k,"ho",2;
 quoted q,"hi";
 charcount n,"é字";
 reversetext rev,"é字";
 nonblank rows," a\r\n  \r\nb\r";
 padleft left,"é",3;
 padright right,"é",3;
 say a,b,c,d,e,f,g,h,i,j,joined,k,q,n,rev;
 say rows,left,right,"!";
 `, "ink INK true true false k in a!a! 2 -1 a..b hoho \"hi\" 2 字é\n[ a b]   é é   !\n")
}

func TestCollectionDiagnostics(t *testing.T) {
	for src, want := range map[string]string{
		"fold a,a in [1],0 -> add a,a;": "distinct",
		"collect a,i in range(1.5);":    "integer count",
		"var a,float(TRUE);":            "expects a number",
		"var b,TRUE; say -b;":           "expected number",
	} {
		if _, err := compiler.Compile("invalid.asm2", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", src, err)
		}
	}
}
