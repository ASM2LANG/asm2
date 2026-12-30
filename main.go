package main

import (
	"asm2/lang/compiler"
	"asm2/lang/internal/lsp"
	"embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Bundle the same asm2 interpreter shipped as the editable example.
// Ink input stays data, including when it contains Go-looking text.
//
//go:embed examples/ink/*.asm2
var inkSources embed.FS

func runInk(file string) error {
	const entry = "examples/ink/main.asm2"
	data, err := inkSources.ReadFile(entry)
	if err != nil {
		return err
	}
	src, err := compiler.CompileWithLoader(entry, string(data), func(name string) ([]byte, error) {
		return inkSources.ReadFile(filepath.ToSlash(name))
	})
	if err != nil {
		return err
	}
	return runGo(src, ".", []string{file})
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if (len(args) == 1 || len(args) == 2 && args[1] == "--stdio") && args[0] == "lsp" {
		return lsp.Serve(os.Stdin, os.Stdout)
	}
	if len(args) == 1 && args[0] == "stdlib" {
		paths, err := compiler.StandardPackages()
		if err != nil {
			return err
		}
		for _, path := range paths {
			fmt.Println(path)
		}
		return nil
	}
	var output string
	if len(args) == 4 && args[0] == "build" {
		if args[1] == "-o" {
			output = args[2]
			args = []string{"build", args[3]}
		} else if args[2] == "-o" {
			output = args[3]
			args = args[:2]
		}
	}
	var programArgs []string
	if len(args) >= 3 && args[0] == "run" && args[2] == "--" {
		programArgs = args[3:]
		args = args[:2]
	}
	if len(args) != 2 || (args[0] != "transpile" && args[0] != "run" && args[0] != "check" && args[0] != "build") {
		return fmt.Errorf("usage: asm2 <transpile|check|run> <file.asm2|directory|-> [-- program-args...] or asm2 <check|run|transpile> file.ink or asm2 build [-o output] <file.ink|file.asm2|directory> or asm2 stdlib | lsp")
	}
	file := args[1]
	var input []byte
	var err error
	if file == "-" {
		input, err = io.ReadAll(os.Stdin)
	} else {
		if st, e := os.Stat(file); e == nil && st.IsDir() {
			file = filepath.Join(file, "main.asm2")
		}
		if args[0] == "run" && filepath.Ext(file) == ".ink" {
			if len(programArgs) > 0 {
				return fmt.Errorf("Ink does not accept extra arguments")
			}
			return runInk(file)
		}
		input, err = os.ReadFile(file)
	}
	if err != nil {
		return err
	}
	if args[0] == "check" && filepath.Ext(file) == ".ink" {
		return compiler.CheckInk(file, string(input))
	}
	if args[0] == "check" && filepath.Ext(file) == ".aon" {
		return compiler.CheckAON(file, string(input))
	}
	if filepath.Ext(file) == ".ink" {
		input, err = compiler.TranspileInk(file, string(input))
		if err != nil {
			return err
		}
		if args[0] == "transpile" {
			_, err = os.Stdout.Write(input)
			return err
		}
	}
	src, err := compiler.Compile(file, string(input))
	if err != nil {
		return err
	}
	switch args[0] {
	case "transpile":
		_, err = os.Stdout.Write(src)
		return err
	case "check":
		return nil
	case "build":
		if output == "" {
			base := filepath.Base(file)
			if file != args[1] {
				dir, _ := filepath.Abs(args[1])
				base = filepath.Base(dir)
			} else {
				base = strings.TrimSuffix(base, filepath.Ext(base))
			}
			if base == "-" || base == "" {
				base = "program"
			}
			if runtime.GOOS == "windows" {
				base += ".exe"
			}
			output = base
		}
		dest, err := filepath.Abs(output)
		if err != nil {
			return err
		}
		original, _ := filepath.Abs(file)
		if original == dest {
			return fmt.Errorf("output would overwrite the source")
		}
		return goTool(src, filepath.Dir(file), []string{"build", "-o", dest}, nil)
	}
	return runGo(src, filepath.Dir(file), programArgs)
}

func runGo(src []byte, workingDir string, programArgs []string) error {
	return goTool(src, workingDir, []string{"run"}, programArgs)
}

func goTool(src []byte, workingDir string, flags, programArgs []string) error {
	dir, err := os.MkdirTemp("", "asm2-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, src, 0600); err != nil {
		return err
	}
	cmd := exec.Command("go", append(append(flags, path), programArgs...)...)
	cmd.Dir = workingDir
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	return cmd.Run()
}
