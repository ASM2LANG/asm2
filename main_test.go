package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInkBuild(t *testing.T) {
	src := filepath.Join(t.TempDir(), "main.ink")
	output := filepath.Join(t.TempDir(), "app.exe")
	for _, tc := range []struct {
		program, want string
		fails         bool
	}{
		{`fn square(x: int) -> int { return x*x; } say square(7);`, "49\n", false},
		{`say 1/0;`, src + ":1:6: division by zero\n", true},
		{`fn again() -> int {return again();} say again();`, "stack limit exceeded", true},
	} {
		if err := os.WriteFile(src, []byte(tc.program), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"build", "-o", output, src}); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(src); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(output)
		cmd.Dir = t.TempDir()
		out, err := cmd.CombinedOutput()
		if (err != nil) != tc.fails || !strings.Contains(string(out), tc.want) {
			t.Fatalf("%s: got %q, %v", tc.program, out, err)
		}
	}
}
