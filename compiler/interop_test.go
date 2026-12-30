package compiler_test

import (
	"asm2/lang/compiler"
	"strings"
	"testing"
)

func TestReceiverMethods(t *testing.T) {
	runProgram(t, "receivers", `
 var builder, strings.Builder{};
 call builder.WriteString("abc");
 print builder.String(), time.UTC.String();
 var buf, bytes.NewBufferString("go");
 var [n, err], buf.WriteString("lang");
 cmp err, nil;
 jne failed;
 call buf.WriteString("!");
 var length, 0;
 call length, buf.Len();
 print n, buf.String(), length;
 buf.Reset();
 print buf.Len();
 var stamp, time.Unix(0, 0);
 call length, stamp.UTC().Year();
 print length, time.Unix(0, 0).UTC().Month().String();
 ret;
 failed:
 print err.Error();
 `, "abc UTC\n4 golang! 7\n0\n1970 January\n")
}

func TestCallbacks(t *testing.T) {
	runProgram(t, "callbacks", `
 fn upper[rune ch] -> rune (
  push ret, unicode.ToUpper(ch);
 )
 var transform, @upper;
 print strings.Map(transform, "Go!");
 var words, ["a", "begin", "c"];
 var index, slices.IndexFunc(words, @long);
 print index;
 fn long[string word] -> bool (
  push ret, strings.HasPrefix(word, "b");
 )
 var dates, [time.Unix(1, 0),time.Unix(2, 0)];
 print slices.IndexFunc(dates, @second);
 fn second[time.Time stamp] -> bool (
  push ret, stamp.Equal(time.Unix(2, 0));
 )
 `, "GO!\n1\n1\n")
}

func TestGenericResults(t *testing.T) {
	runProgram(t, "generics", `
 var nums, [8, 5, 7];
 slices.Sort(nums);
 var [i, found], slices.BinarySearch(nums, 7);
 var m, 0;
 call m, slices.Max(nums);
 print nums, i, found, m;
 var words, slices.Clone(strings.Fields("b c a"));
 print slices.Min(words), slices.Max([4,5,6]);
 print cmp.Compare(4, 8);
 var stamps, slices.Clone([time.Unix(0,0)]);
 print stamps[0].UTC().Year();
 `, "[5 7 8] 1 true 8\na 6\n-1\n1970\n")
}

func TestInteropDiagnostics(t *testing.T) {
	for src, want := range map[string]string{
		`var b, bytes.NewBufferString("a"); b.Missing();`:                                 "unknown exported method",
		`var b, bytes.NewBufferString("a"); var x, b.WriteString("x");`:                   "exactly one result",
		`var b, bytes.NewBufferString("a"); call b.WriteString(2);`:                       "cannot use",
		`print strings.Map(@missing, "a");`:                                               "unknown callback",
		`fn bad[int x] -> int (push ret, x;) print strings.Map(@bad, "x");`:               "cannot use",
		`print slices.Max([TRUE, FALSE]);`:                                                "cannot infer",
		`var [x,y], slices.Max([1,2]);`:                                                   "returns 1 results",
		`fn bad[string s] -> bool (push ret, TRUE;) print slices.IndexFunc([1,2], @bad);`: "cannot infer",
	} {
		t.Run(src, func(t *testing.T) {
			_, err := compiler.Compile("bad.asm2", "\n"+src)
			if err == nil || !strings.HasPrefix(err.Error(), "bad.asm2:2:") || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q, got %v", want, err)
			}
		})
	}
}
