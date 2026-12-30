# asm2

asm2 is an experimental, statically typed language that compiles to standalone Go.
Each instruction puts its destination first. Top-level instructions run inside a generated
Go `main` function. Each `fn` compiles to a separate Go function.

```asm2
var x, 10;
const step, 2;
add x, step;
mul x, 3;
print x;  // 36
```

## Try it

Use the Go toolchain specified in `go.mod`. The compiler uses the standard library. The optional window example uses raylib.

```sh
go run . run examples/hello.asm2
go run . run examples/control.asm2
go run . run examples/stdlib.asm2
go run . stdlib
go run . check examples/robot.asm2
go run . transpile examples/robot.asm2 > /tmp/robot.go
go run /tmp/robot.go
go test ./...
```

To build the CLI, run `go build -o asm2 .`. The `check`, `transpile`, and `run` commands accept
`-` for standard input. For example, an agent can check generated source with
`printf 'var x, 10; add x, 1;' | ./asm2 check -`.
A successful check is silent. Errors go to stderr with a nonzero exit status
and a `file:line:column` location. Type errors can point to the start of a
statement or type definition. Only `run` executes the program.

Go callers can use `compiler.Compile(filename, source)` from `asm2/lang/compiler`.
It returns formatted Go bytes and an error. Source diagnostics use `*compiler.Error`.

## Play Gap Rush

Run `go run . run examples/gap_rush.asm2` from this directory on a desktop
with raylib support. Press **Space** to launch or retry, steer with **Left**
and **Right**, and press **Esc** to quit. Each gate adds a point. The gaps
narrow and the gates accelerate as your score rises. Best score lasts until
you close the window.

[The game source](examples/gap_rush.asm2) starts with the steering and
collision functions. The `frame:` loop polls input, updates the simulation,
and draws the scene. To check the program without opening a window, use
`go run . check examples/gap_rush.asm2`.

## Declarations

```asm2
var (
    score, 10;
    label, "player";
    state, .ready;
    speed, 1.25;
)
const (
    enabled, TRUE;
    flag, .false;
)
```

The initializer fixes the type. Declare names before use. Each declaration or
instruction ends in a semicolon. Parenthesized groups allow an optional final
semicolon after the closing parenthesis. Use `//`, `/* ... */`, or an em dash
for comments. A dash followed by a space after a semicolon also starts a comment.

| Type | Example | Go representation |
| --- | --- | --- |
| Atom | `.false` | distinct named string type |
| String | `"hello"` or `“hello”` | string |
| Integer | `-42` | int |
| Float | `1.11` | float64 |
| Bool | `TRUE` or `FALSE` | bool |
| Array | `[4, 8]` | [2]int |
| Construction | `Point{x: 4, y: 8}` | named struct |
| Enumeration | `Mode.Idle` | named string type with typed constants |

Atoms are symbolic names. The atom `.false`, the string `"false"`, and the
boolean `FALSE` print alike but have different types. Straight quotes support
Go escapes. Curly quotes preserve the enclosed text literally.
Constants require Go-compatible constant values. Arrays and constructions use
`var`. Go identifiers such as `bool` are automatically escaped in generated code.

## Instructions

| Instruction | Effect |
| --- | --- |
| `mov x, y;` | Copy y into x |
| `add x, y;` | Add y to x or concatenate strings |
| `sub x, y;` | Subtract y from x |
| `mul x, y;` | Multiply x by y |
| `div x, y;` | Divide x by y, truncating integer results toward zero |
| `print x, y;` | Print space-separated values and a newline |

### Three-operand arithmetic

`add`, `sub`, `mul`, and `div` also accept `destination, left, right`.
The two-operand form updates the destination in place. The three-operand
form reads both inputs before writing the result to the declared destination.

```asm2
var gap, 400;
var width, 105;
var leftEdge, 0;
var rightEdge, 0;
sub leftEdge, gap, width;
add rightEdge, gap, width;
print leftEdge, rightEdge;  // 295 505
sub leftEdge, 10;           // 285
```

All operands must have the same type. A destination can be a variable,
a field, or an indexed element. Array literals are nonempty and homogeneous.
Length is part of the type. Indexing starts at zero.

## Constructions and enumerations

```asm2
enum Mode (
    Idle;
    Moving;
)
construction Robot (
    id, Atom;
    mode, Mode;
    position, [2]Integer;
)
var bot, Robot{id: .scout, mode: Mode.Idle, position: [0, 0]};
mov bot.mode, Mode.Moving;
add bot.position[0], 4;
print bot.mode, bot.position; // Moving [4 0]
```

Omitted fields receive Go zero values, including an empty string for an
uninitialized enum.

## Labels, comparisons and jumps

```asm2
var n, 3;
loop:
    print n;
    sub n, 1;
    cmp n, 0;
    jg loop;
```

This prints 3, 2, and 1. Use `jmp label;` for an unconditional jump.
A label ends with a colon and belongs to the current function. The top-level
program has its own labels. Both forward and backward jumps work.

Follow `cmp left, right;` immediately with one or more conditional jumps.
The operands are evaluated once. The first matching jump wins. If none match,
execution continues after the last jump.

| Jump | Condition |
| --- | --- |
| `je` | equal |
| `jne` | unequal |
| `jl` | less than |
| `jle` | less than or equal |
| `jg` | greater than |
| `jge` | greater than or equal |

The operands must have the same type. All types support equality.
Integers, floats and strings also support ordering. Variables start with
their Go zero value. Jumping over an initializer leaves the current value
unchanged. Jumping back through it runs the initializer again.

## Functions

```asm2
fn greet[string who, int count] -> string (
    var message, "Hi ";
    add message, who;
    print count;
    push ret, message;
)

var text, "";
call text, greet("Ada", 3);
print text;
```

- Write parameters as `type name` inside square brackets. Use `[]` for no arguments.
  The short type names are `int`, `float`, `string`, `bool`, and `atom`.
  The original type names, user-defined types, and fixed arrays also work.
- Arguments pass by value. A local declaration can shadow a parameter once,
  including with a different type. Functions cannot access top-level variables.
- `push ret, value;` writes the typed return register and continues execution.
  `ret;` returns immediately. Reaching the closing parenthesis also returns.
  A typed function must contain a `push ret`. A path that skips every push
  returns the type's zero value. At top level, `ret;` exits the program.
- `call destination, name(arguments);` stores a result in an existing variable,
  field, or array element. For a function without a result, omit the arrow
  or use `-> void` and invoke it with `call name(arguments);`.
- Calls can precede definitions. Recursion and mutual recursion are supported.
  See [the factorial example](examples/control.asm2).

## Go standard library

Go standard packages are available directly. Use `go run . stdlib` to list
public import paths for the active Go toolchain and platform. The compiler
loads package signatures on demand and emits only the imports the program uses.

```asm2
const pi, math.Pi;
var radius, math.Sqrt(16.0);
var label, strings.ToUpper("radius");
fmt.Println(label, radius);
print filepath.Base("examples/stdlib.asm2");
```

Use a short name like `filepath` or the dotted path `path.filepath`. When
several packages share the last segment, use a full path such as
`math.rand.Intn(10)` or declare an explicit alias. Local names and explicit
aliases take precedence. Use `std.strings.ToUpper("hello")` if a variable
named `strings` is in scope.

Single-result calls, exported constants, and exported package variables can
appear as operands. Use brackets to bind multiple results from one call.
Each name must be new. Check errors with `cmp err, nil;` and a conditional jump.

```asm2
var [number, err], strconv.Atoi(strings.TrimSpace(" 42 "));
cmp err, nil;
jne invalid;
print number;
ret;
invalid:
print err;
```

See [the standard-library example](examples/stdlib.asm2). Package discovery
covers public Go packages. The interop supports package-level calls and
values. Receiver methods, callbacks written in asm2, and generic result
inference are still unsupported.

## Package aliases and external Go libraries

Declare a package alias at the top level before its first use. Functions
can use aliases too. Each alias reserves its name for the rest of the file.
The compiler loads a package on first use.

```asm2
alias str, "strings";
alias out, "fmt";

var message, str.ToUpper("hello");
call message, str.Repeat(message, 2);
out.Println(message);  // HELLOHELLO
```

Use `var` to infer the result type, or `call destination, alias.Function(...);`
to update an existing destination. Both forms require a single result and
apply the same numeric conversions. To discard results, write
`alias.Function(...);` or `call alias.Function(...);`.

The original `call_from_go` form accepts a quoted package path or an alias.

```asm2
var message, "";
call_from_go message, "strings".ToUpper("hello");
call_from_go "fmt".Println(message);
```

A variable can also take its type from a single-result Go call.

```asm2
alias rl, "raylib";
var mint, rl.GetColor(0x35F6D2FF);
var size, rl.MeasureText("READY", 24);
```

This lets asm2 store values such as Go's `color.RGBA` and pass them back to
Go. Initializers convert built-in integer results to `int` and `float32` to
`float64`. Integer conversion can truncate values outside the native range.
Generic Go functions are unsupported in initializers.

Use an exported package function. With a destination, `call_from_go`
requires one directly assignable Go result. Without a
destination, any results are discarded. The compiler uses `go list` in the
working module to load package signatures. Add external dependencies to that
module with `go get` before compiling. Only run programs whose Go calls you trust.

```asm2
fn create[int x, string y] -> int (
    var x, “string”;
    var z, 1000;
    var y, 720;
    call_from_go “raylib”.InitWindow(z, y, x);
    push ret, y;
)
```

Here the local `y` shadows the string parameter, so the function returns
an integer. To return the title, use `-> string` and `push ret, x;` instead.
The shorthand `"raylib"` resolves to `github.com/gen2brain/raylib-go/raylib`.
The compiler converts integer arguments to the Go integer widths requested by
the function and floats to `float32` when required. Narrowing can lose range
or precision. The [window example](examples/window.asm2) opens and closes
a window immediately. Use `go run . check examples/window.asm2` to check it
without launching the GUI.
