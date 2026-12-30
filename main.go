package main

import (
	"asm2/lang/compiler"
	"asm2/lang/internal/lsp"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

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
	if len(args) != 2 || (args[0] != "transpile" && args[0] != "run" && args[0] != "check") {
		return fmt.Errorf("usage: asm2 <transpile|check|run> <file.asm2|directory|-> or asm2 stdlib | lsp")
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
		input, err = os.ReadFile(file)
	}
	if err != nil {
		return err
	}
	if args[0] == "check" && filepath.Ext(file) == ".aon" {
		return compiler.CheckAON(file, string(input))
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
	}
	dir, err := os.MkdirTemp("", "asm2-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, src, 0600); err != nil {
		return err
	}
	cmd := exec.Command("go", "run", path)
	cmd.Dir = filepath.Dir(file)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	return cmd.Run()
}
