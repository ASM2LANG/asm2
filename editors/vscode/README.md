# asm2 Language

Version 0.10 adds nested operands, comparisons and boolean expressions. Import `"std/list"`, `"std/math"` or `"std/text"` for completions. Use library keywords as instructions or values such as `mean(take(sorted(scores), 3))`.

The editor recognizes generic type registers such as `%T`, inline Go selectors such as `{rl}.InitWindow`, and package-level Go blocks ending in `, declare;`.

Open an `.ink` file for Ink syntax highlighting and live syntax and type diagnostics. asm2 also recognizes `token`, `lex`, `staticly_analyze` with custom analysis passes, `reject`, `say`, `repeat`, `embed` and inline Go blocks.

Open an `.aon` file for asm2 Object Notation highlighting and live validation. The editor also recognizes file instructions and `defmacro` definitions.

Open an `.asm2` file for syntax highlighting, compiler diagnostics, completion, hover, go-to-definition find references and project-wide symbol search. Go-to-definition works on relative imports, functions and macros. Changes to an unsaved dependency recheck its callers.

The extension includes a native asm2 language server. Open a trusted folder and put Go on your PATH to check Go package calls. Go dependencies resolve from the asm2 entry file’s directory. To use another build, set `asm2.serverPath` to its absolute path and reload the window. The extension never runs your asm2 program.
