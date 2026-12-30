# Ink

Ink is a statically checked language with an interpreter and a transpiler written in asm2.
Try these commands from the repository root.

```sh
go run . run examples/ink/demo.ink
go run . check examples/ink/demo.ink
```

The CLI embeds [main.asm2](main.asm2) and [machine.asm2](machine.asm2).
To work on the interpreter itself, run the editable asm2 project directly.
Arguments after `--` go to the program. Relative paths in this mode start in
`examples/ink/`.

```sh
go run . run examples/ink
go run . run examples/ink -- --check demo.ink
go run . run examples/ink -- demo.ink
```

## Compiling Ink

Build a native executable or inspect each step from the repository root.

```sh
go run . build -o /tmp/ink-demo examples/ink/demo.ink
/tmp/ink-demo
go run . transpile examples/ink/demo.ink > /tmp/demo.asm2
go run . transpile /tmp/demo.asm2 > /tmp/demo.go
go build -o /tmp/manual-demo /tmp/demo.go
```

The [asm2 transpiler](backend.asm2) lowers the checked instruction plan
to functions, registers, labels and jumps. The executable needs neither
the Ink source nor the interpreter. To try edits to the grammar or backend
directly, run the [editable entry point](transpile.asm2) with an input path
relative to `examples/ink` or an absolute path.

```sh
go run . run examples/ink/transpile.asm2 -- demo.ink > /tmp/demo.asm2
go run . run /tmp/demo.asm2
```

## A small program

```ink
fn total(n: int) -> int {
    let result = 0;
    while n > 0 {
        result = result + n;
        n = n - 1;
    }
    return result;
}

let score: int = total(5);
if score >= 10 && score < 20 {
    print "Double digits!";
} else {
    say score;
}
repeat 2 { say "Done"; }
```

The result is `Double digits!` and two lines of `Done`. The
[demo](demo.ink) also uses recursion and the original `repeat 3 -> "tick";`
syntax.

## Rules

- Values are `int`, `float`, `string` or `bool`. Declare a local with
  `let x = 1;` or `let x: int = 1;`. Reassignment preserves its type.
  Blocks create scopes. Inner declarations can shadow outer names.
- From tightest to loosest, operators are unary `-` and `!`, then
  `* / %`, `+ -`, `< <= > >=`, `== !=`, `&&`, and `||`. Use parentheses
  to group expressions. The last two operators short-circuit.
- Both operands must have matching types. Integer division truncates
  toward zero. Remainder requires integers. Strings support concatenation
  with `+` and lexicographic comparison. Booleans use `true` and `false`.
- `if`, `else if`, `else` and `while` use braced blocks. Conditions must
  be booleans. `repeat n { ... }` evaluates its integer count once.
- Functions are top-level and take typed parameters by value. Calls can
  precede declarations. Recursion and mutual recursion work. Functions
  can use their parameters, local variables and other functions. Pass
  top-level variables explicitly. Every function needs a result type and
  must return a matching value on all paths the checker can establish.
- `say expression;` prints one line. `print` is an alias defined with
  `token say, "print";` in [main.asm2](main.asm2).
- End simple statements with semicolons. Use `//` or `/* ... */` for
  comments. Strings accept double quotes with Go escapes or raw backticks.

## How the interpreter works

The [entry point](main.asm2) drops the executable name with `skip` from
`std/list`. An array pattern such as `case ["--check", _]` recognizes
the flag and file name. The entry point reads the file, registers
`print` as another spelling of `say` and calls
`lex` and `staticly_analyze`. The [asm2 grammar](grammar.asm2) supplies two passes.

```asm2
staticly_analyze program, tokens, @inkParse, @inkCheck;
```

`inkParse` collects signatures, parses expressions, resolves scopes,
emits instructions and records the types that must agree. `inkCheck`
validates those constraints, checks operator types and links calls. The pipeline checks unused functions
and both arms of a conditional before execution starts. A successful check
doesn't guarantee termination or rule out runtime errors such as division by zero.

The grammar defines four instructions with `keyword`. `expect` consumes
required syntax, `takeIf` branches when a token matches, `emit` writes
an instruction and `patch` fills in a forward branch target. Operator
precedence and the machine's opcode dispatch use `match`.

The [backend](backend.asm2) builds each function header from a list
comprehension. `extraArgs` uses `jointext` from `std/text` to put commas
between arguments and omits the leading comma for zero parameters.

```asm2
collect fields, i in range(params) -> fmt.Sprintf("InkReg v%d",i);
extraArgs fields;
```

These are asm2 implementation features. The Ink source syntax stays the same.

The [asm2 machine](machine.asm2) executes instructions with a program counter,
a stack and saved call frames. The checked Document contains `locals` and
`code`. Each instruction has `op`, `n`, `file`, `line` and `column`.
Some instructions also carry a type, value or call information. To inspect
the plan, add `save "plan.aon", program;` after analysis in the entry point.

The machine has 16,384 cells shared by locals and operands and 1,024 call
frames. Exceeding these limits reports an error at the source instruction.
The analyzer limits nesting to 512. Ink source is passed to the interpreter
as data. Only trusted asm2 source can embed Go statements.


## Changing Ink

Edit [grammar.asm2](grammar.asm2) and run `go run . run examples/ink`
to try a change immediately. From the repository root, run
`go generate ./compiler` after changing the grammar or backend. This updates the
[generated transpiler](../../compiler/ink_backend.go) and the
[generated checker](../../compiler/analysis_runtime.go) used by the CLI
check command, VS Code and the legacy two-operand instruction. Rebuild
the editor extension to pick up compiler changes.

To build a different language, supply your own callbacks. The
[Chant demo](../chant/main.asm2) uses only asm2 instructions and accepts
a different syntax. It does not require regenerating the compiler.
