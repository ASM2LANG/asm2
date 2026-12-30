# asm2 language reference

[Back to the project README](README.md)

Run the shell commands from the repository root unless a section says otherwise.
The asm2 snippets illustrate individual features. For complete programs, see
[the examples directory](examples).

- **Running programs** — [Try it](#try-it) · [Building executables](#building-executables) · [Projects and imports](#projects-and-imports)
- **Language basics** — [Declarations](#declarations) · [Instructions](#instructions) · [Nested operands](#nested-operands) · [Constructions and enumerations](#constructions-and-enumerations) · [Labels, comparisons and jumps](#labels-comparisons-and-jumps) · [Functions](#functions) · [Type registers](#type-registers)
- **Working with data** — [List comprehensions](#list-comprehensions) · [Pattern matching](#pattern-matching) · [Built-in asm2 modules](#built-in-asm2-modules) · [asm2 Object Notation (.aon)](#asm2-object-notation-aon)
- **Extending asm2** — [Custom keywords](#custom-keywords) · [Instruction macros](#instruction-macros) · [Programmable macros](#programmable-macros) · [Output, repetition and embedded instructions](#output-repetition-and-embedded-instructions)
- **Calling Go** — [Go standard library](#go-standard-library) · [Package aliases and external Go libraries](#package-aliases-and-external-go-libraries) · [Inline Go](#inline-go)
- **Building a language** — [Word parsing and writing a language](#word-parsing-and-writing-a-language) · [Custom tokens, lexical analysis and type checking](#custom-tokens-lexical-analysis-and-type-checking) · [Writing your own analyzer](#writing-your-own-analyzer)
- **Tools and games** — [VS Code and the language server](#vs-code-and-the-language-server) · [Play Glowroot](#play-glowroot) · [Play Gap Rush](#play-gap-rush)

## Try it

Use the Go toolchain specified in `go.mod`. The compiler uses the standard library. The graphical examples use raylib.

```sh
go run . run examples/hello.asm2
go run . run examples/control.asm2
go run . run examples/stdlib.asm2
go run . run examples/callbacks.asm2
go run . run examples/closures.asm2
go run . run examples/energy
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

## Building executables

`build` accepts an Ink file, an asm2 file or an asm2 project directory.
Use `-o` to choose the executable path. To inspect the intermediate files,
run each step separately.

```sh
go run . build -o /tmp/ink-demo examples/ink/demo.ink
/tmp/ink-demo

go run . transpile examples/ink/demo.ink > /tmp/demo.asm2
go run . transpile /tmp/demo.asm2 > /tmp/demo.go
go build -o /tmp/manual-demo /tmp/demo.go
```

The [Ink backend](examples/ink/backend.asm2) is written in asm2.
`compiler.TranspileInk(filename, source)` returns asm2 bytes and an error.
See [Compiling Ink](examples/ink/README.md#compiling-ink) to edit the backend.

## Projects and imports

Use `main.asm2` as the entry file when passing a directory. A file path
still selects that specific file. Try the [energy project](examples/energy/main.asm2).

```sh
go run . check examples/energy
go run . run examples/energy
go run . transpile examples/energy > /tmp/energy.go
```

```asm2
import "lib/battery.asm2";
import "lib/limits.asm2";

var pack, Battery{level: 60};
call pack, boost(pack, 15);
recharge!(pack.level, 30);
print pack.level;  // 100
```

- Put imports at the top level. Local file paths are relative to the importing file and
  must end in `.asm2`. Built-in modules use names such as `"std/list"`. Use `alias` for Go packages.
- Only explicitly imported files and their dependencies join the program.
  Dependencies run before their importers, in depth-first import order.
  Each normalized path loads once. Missing files and cycles are errors.
- Files share one namespace and the existing asm2 scope rules. Imported
  top-level variables are visible to top-level code. Pass values into named
  functions or use a closure for shared state. Avoid duplicate declarations.
- The entry file's directory is the working directory for `run` and Go
  dependency resolution. Standard input uses the current directory.
- The Go API `compiler.CompileWithLoader(filename, source, readFile)` accepts
  a custom import reader with the same signature as `os.ReadFile`.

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
| `mod x, y;` | Store the integer remainder of x divided by y in x |
| `print x, y;`, `say x, y;` | Print space-separated values and a newline |

### Three-operand arithmetic

`add`, `sub`, `mul`, `div`, and `mod` also accept `destination, left, right`.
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

## Nested operands

Keep the instruction first. Supply a destination to write a result, or
put the inputs in parentheses to use the result inside another instruction.

```asm2
var points, 0;
add points, mul(4, 10), 5;
say points;                        // 45
say add(mul(4, 10), 5);            // 45
say and(ge(points, 40), lt(points, 50)); // true
```

| Form | Meaning |
| --- | --- |
| `add(a, b)`, `sub(a, b)`, `mul(a, b)`, `div(a, b)`, `mod(a, b)` | Arithmetic with matching operand types. Integer division truncates toward zero. |
| `eq(a, b)`, `ne(a, b)`, `lt(a, b)`, `le(a, b)`, `gt(a, b)`, `ge(a, b)` | Boolean comparisons |
| `and(a, b)`, `or(a, b)`, `not(a)` | Boolean logic. The first two skip the second input when the first decides the result. |
| `f(x)`, `call f(x)`, `f[int](x)` | Call an asm2 function or closure that returns a value. Generic functions can infer their types. |
| `sorted(xs)[0]`, `box(x).val` | Index an array or slice result, or read a construction field |

All three standard modules support this syntax. A custom keyword can also
act as an expression if it declares its first operand as the destination
and accepts values for the remaining operands.

```asm2
import "std/list";
import "std/math";

keyword best, [%dst, %scores, %count] (
    var %dst, take(reversed(sorted(%scores)), %count);
)

var scores, [40, 85, 60, 95];
best winners, scores, 2;
say winners;                      // [95 85]
say mean(best(scores, 2));        // 90
collect bonus, x in winners -> add(x, div(x, 10));
say bonus;                        // [104 93]
```

In the expression form, asm2 evaluates each input once, supplies a private
destination, and keeps local declarations and labels inside the expression.
The statement form still substitutes operand syntax directly. Use it for
keywords that need labels, field names or writable operands. Expression
nesting is limited to 128 levels.

Run [the scoring example](examples/expressions.asm2) with
`go run . run examples/expressions.asm2`.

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
  including with a different type. Named `fn` definitions have their own
  scope. Use a closure for shared access to enclosing variables.
- `push ret, value;` writes the typed return register and continues execution.
  `ret;` returns immediately. Reaching the closing parenthesis also returns.
  A typed function must contain a `push ret`. A path that skips every push
  returns the type's zero value. At top level, `ret;` exits the program.
- `call destination, name(arguments);` stores a result in an existing variable,
  field, or array element. For a function without a result, omit the arrow
  or use `-> void` and invoke it with `call name(arguments);`.
- Calls can precede definitions. Recursion and mutual recursion are supported.
  See [the factorial example](examples/control.asm2).

### Capturing closures

Use `closure` to declare a local function. Its body can read and update
variables already declared in its enclosing scope, including parameters.
Closures share those bindings by reference. Each invocation of an enclosing
function creates fresh local bindings. A closure has its own labels and
return register. Declare it before calling it or passing it to Go with `@`.

```asm2
var total, 0;
closure bump[int step] -> int (
    add total, step;
    push ret, total;
)
var result, 0;
call result, bump(3);
call result, bump(4);
print total, result;  // 7 7
```

Nested closures can capture variables from multiple enclosing scopes.
A parameter with the same name takes precedence. Captured constants remain
read-only. A jump that skips the declaration leaves the closure uninitialized.

## Type registers

Use `%T` for a type parameter. A function lists type registers before its
ordinary parameters. Each register defaults to `any`. The other constraints
are `comparable`, `integer`, `number` (integers and floats) and `ordered`
(numbers and strings).

```asm2
construction Pair[%A, %B] (left, %A; right, %B;)

fn twice[%T: number][%T x] -> %T (
    add x, x;
    push ret, x;
)

var p, Pair[string,int]{left:"score",right:12};
var n, 0;
call n, twice[int](p.right);
call n, twice(n);
say p.left, n;
```

Supply construction types explicitly. Function calls can infer type arguments
from operands. Use `@twice[int]` to pass a specialized callback.
See [generic.asm2](examples/generic.asm2) for a comparison and jump example.

## List comprehensions

`collect` declares a new typed slice. Put the destination first, followed by
the iterator and input, optional comparisons, and an optional projection.

```asm2
var nums, [-2, 0, 1, 2, 3, 4];
collect positives, x in nums, jg 0;
collect squares, x in nums, jg 0 -> mul x, x;
collect even, x in nums, cmp mod x, 2, je 0 -> mul x, x;
say positives;  // [1 2 3 4]
say squares;    // [1 4 9 16]
say even;       // [4 0 4 16]
```

The source array or slice is evaluated once. The iterator is local to the
instruction. Comparisons use `je`, `jne`, `jl`, `jle`, `jg` and `jge`.
Separate multiple tests with commas. They run left to right and stop on
the first failure. By default they compare the current element. Use
`cmp value, je target` to compare a computed value instead.

After `->` use an operand, a Go expression supported by asm2, a binary
instruction (`add`, `sub`, `mul`, `div`, `mod`), or an asm2 function such
as `-> call double[int](x)`. Type arguments can also be inferred, as in
`-> double(x)`. Omit the arrow to keep the selected elements unchanged.
The integer remainder instruction also works alone as `mod dst, x, 2;`.

Use `range(n)` inside `collect` and `fold` for indices from zero through
`n - 1`. Nonpositive counts run zero times. `len(xs)` counts array or slice
elements, or bytes for a string. `float(x)` converts a number to a float.
Unary minus also works with numeric variables and fields.

`fold` declares one accumulator, initializes it with the seed after the
source, then updates it for each selected element. An empty input returns
the seed. Its type normally comes from the seed. Integer literal seeds
adapt to float elements and numeric type registers.

```asm2
collect ids, i in range(5);                        // [0 1 2 3 4]
fold total, x in ids, 0 -> add total, x;         // 10
fold big, x in ids, 0, jg 2 -> add big, x;       // 7
fold sumf, x in ids, 0.0 -> add sumf, float(x);  // 10.0
```

## Pattern matching

`match` evaluates the subject once and runs the first matching case.
Comma-separated alternatives share a body. An optional final `_` handles
everything else. Without it an unmatched value skips the block.

```asm2
match 7 (
    case 0, 1 (say "small";)
    case jg 5 (say "large";)
    case _ (say "other";)
)

construction Entry(tag, atom; data, [2]int;)
var e, Entry{tag:.ok, data:[1, 5]};
match e (
    case {tag:.ok, data:[_, jg 4]} (say "accepted";)
    case {tag:.error} (say "error";)
    case _ (say "ignored";)
)
```

Sequence patterns require an exact length. Use `[]` for an empty slice.
Field patterns test only the named construction fields. Both forms nest
and accept `_` for an ignored value. Like `repeat`, case bodies share
the surrounding asm2 variable scope.

## Built-in asm2 modules

Each module is written in asm2 and embedded in the compiler. Import only
the ones you need. In statement form each instruction declares its first
operand as a new destination. In an expression omit the destination. The list operations leave the source unchanged.

See the [full keyword reference](compiler/std/README.md) for operand order,
return types, indexing and empty-input behavior.

| Import | Operations |
| --- | --- |
| [`"std/list"`](compiler/std/list.asm2) | Build ranges, search, sort, slice, rotate, zip, chunk and combine sets |
| [`"std/math"`](compiler/std/math.asm2) | Statistics, number theory, vector math, interpolation and rounding |
| [`"std/text"`](compiler/std/text.asm2) | Search, split, join, normalize, format names, indent and number lines |

```asm2
import "std/list";
import "std/math";
import "std/text";

squares powers, [3, -2, 2];
unique scores, powers;
normalize title, "  ASm2   List   Demo  ";
say title, scores; // asm2 list demo [4 9]
```

Try [collections](examples/collections.asm2) and [a sensor report](examples/statistics.asm2).

```sh
go run . run examples/collections.asm2
go run . run examples/statistics.asm2
```

## asm2 Object Notation (.aon)

Try the [profile project](examples/profile/main.asm2) with
`go run . run examples/profile`. Validate its data independently with
`go run . check examples/profile/player.aon` or `compiler.CheckAON(file, text)`.

```aon
.{
    .name = "Nova",
    .mode = .explore,
    .stats = .{ .energy = 40, .active = TRUE },
    .items = ["rope", "lamp", "pick"],
    "last visit" = nil,
}
```

A document can hold one object, mixed array, atom, string, integer, float,
boolean or nil. Objects accept dot identifiers and double-quoted keys.
Strings support Go escapes and backtick literals. Line and block comments
and trailing commas are allowed. Duplicate keys, trailing values and nesting
beyond 128 levels are errors. Encoding sorts and quotes keys and discards
comments. Data never executes as code.

```asm2
var doc, Document{};
var err, nil;
try err, load doc, "player.aon";
cmp err, nil;
jne failed;
var energy, 0;
get energy, doc, "stats", "energy";
add energy, 1;
set doc, energy, "stats", "energy";
save "updated.aon", doc;
jmp done;
failed:
print err;
done:
```

Declare destinations first. A new `Document{}` starts as an empty object.
Paths are comma-separated string keys and zero-based integer indexes. Omit
the path to operate on the root.

| Instruction | Effect |
| --- | --- |
| `readfile text, path;` | Read a whole file into a string |
| `writefile path, text;` | Create or overwrite a text file |
| `parse doc, text;` | Parse an AON string |
| `encode text, doc;` | Format a document as AON |
| `load doc, path;` | Read and parse an AON file |
| `save path, doc;` | Create or overwrite an AON file |
| `split doc, text, "\n";` | Split by a literal separator into a document array, retaining empty parts |
| `get item, doc, "items", 0;` | Read into a matching scalar or another Document |
| `set doc, item, "items", 0;` | Replace an existing index or add or replace an object key |
| `countof n, doc, "items";` | Count array elements or object keys |

A scalar read requires an exact type match. Use a Document for a subtree
or nil. Retrieved containers share their contents. Inserting a Document
with `set` copies its subtree. Parent containers must already exist.

Prefix any of these instructions with `try err,` to receive a Go error or
nil on success. Failed reads leave the destination unchanged. Without
`try`, errors go to stderr and the program exits with status 1. File access
happens at runtime. The CLI runs from the entry file's directory.

## Custom keywords

Define a top-level instruction using `keyword`. Its operands are syntax
fragments, so an array literal, a construction or a nested Go call can
each be passed as one operand.

```asm2
keyword pos, [%s] (
    collect %%result, %%x in %s, jg 0;
    say %%result;
)

pos [-2, 3, 0, 4];
var values, [8, -1];
pos values;
```

Use `%s` to substitute an operand and `%%name` for a fresh local per
expansion. The brackets list parameters. The body determines which operand
types are valid. In the statement form each use substitutes the original syntax, so store a
side-effecting operand in a local to evaluate it once. Keywords may invoke
other keywords and macros. Recursion and redefinition of instructions are
rejected. Definitions are shared through ordinary asm2 imports.

## Instruction macros

A macro expands at compile time. Declare it at the top level and invoke it
with `!` to distinguish expansion from a runtime call.

```asm2
macro cap[dst, maximum] (
    cmp $dst, $maximum;
    jle %%done;
    mov $dst, $maximum;
%%done:
)

var health, 110;
cap!(health, 100);
cap!(health, 90);
print health;  // 90
```

Use `$name` for a parameter and `%%name` for a fresh label or temporary per
expansion. Other names refer to the caller's scope. Arguments are token
sequences, so an expression used twice can run twice. Store it in a local
first if it must run once. Strings and comments are never substituted.
Macros may invoke other macros. Recursive expansion is rejected. The
compiler checks the expanded instructions in the caller and reports errors
at the invocation or argument. See [the nested macros](examples/energy/lib/limits.asm2).

## Programmable macros

Use `defmacro` to inspect argument syntax and generate instructions at compile
time. The outer parentheses contain one Lisp-style form. The same import
rules, `name!(...);` calls and `%%local` names work with both macro styles.

```asm2
defmacro scale[dst, factor] (
    if (equal factor 2)
        (quasiquote add (unquote dst), (unquote dst);)
        (quasiquote mul (unquote dst), (unquote factor);)
)
defmacro times[n, body] (
    repeat n (quasiquote (splice body))
)

var energy, 40;
scale!(energy, 2);
times!(3, (add energy, 1;));
print energy; // 83
```

The compiler binds each parameter to the original tokens. Passing a variable
named `two` selects the multiplication branch even if it holds 2 at runtime.

| Form | Result |
| --- | --- |
| `(quote print x;)` | Literal instruction tokens |
| `(quasiquote print (unquote x);)` | Insert the syntax bound to x |
| `(splice body)` inside quasiquote | Insert the contents of one delimited group, stripping its outer pair |
| `(equal a b)` | Compare syntax token by token |
| `(if test yes no)` | Evaluate only the selected branch for TRUE or FALSE |
| `(first x)`, `(rest x)` | Take or drop the first token or balanced group |
| `(concat a b ...)` | Join syntax sequences |
| `(repeat n x)` | Copy the result of x a nonnegative decimal number of times |

Quote literal identifiers. Use a grouped argument like `(add x, 1;)` for
a block containing commas or semicolons. The evaluator has no file or Go
access. Nested evaluation and generated code share the compiler's expansion
limits. A repeated fragment shares its macro-local names across copies.

## Output, repetition and embedded instructions

```asm2
var n, 3;
var total, 0;
embed """
repeat n (
    add total, 2;
    say "total", total;
)
""";
repeat 2 -> "done";
```

- `say` prints its operands on one line, like `print`.
- `repeat count ( instructions )` evaluates an integer count once at
  runtime. A nonpositive count skips the body. Loops can nest.
  `repeat n -> value;` prints the value on each iteration. The Lisp
  macro form `(repeat n syntax)` still expands during compilation.
- `embed` inserts **literal asm2 instructions at compile time**. Use
  double quotes, backticks or triple quotes. For example,
  `embed "add total, 1;";` updates the caller's variable. The inserted
  instructions can call project macros and undergo ordinary compiler
  checks. Runtime strings, input files and variables cannot supply code.
  Use triple quotes followed by `, run;` for inline Go.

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

See [the standard-library example](examples/stdlib.asm2).

### Receiver methods

Call an exported Go method on a value just as you would call a package
function. Use `call` with a destination to write one result into an existing
variable. Use brackets for multiple results. Omit the destination to discard
results. The compiler checks the receiver and argument types.

```asm2
var buffer, bytes.NewBufferString("asm");
var [written, err], buffer.WriteString("2");
cmp err, nil;
jne failed;
var size, 0;
call size, buffer.Len();
print buffer.String(), size;  // asm2 4
call buffer.Reset();
ret;
failed:
print err.Error();
```

Empty braces create the zero value of an exported Go struct, as in
`var builder, strings.Builder{};`. A single result can be the receiver of
another method, as in `print time.Unix(0, 0).UTC().Year();`.

### Callbacks and generic calls

Prefix a named asm2 function with `@` to pass it to Go. The callback can be
declared before or after its use. Its parameter and return types must match
the Go callback signature. It follows the usual asm2 function scoping rules
and cannot capture variables from a caller.

```asm2
fn positive[int x] -> bool (
    push ret, FALSE;
    cmp x, 0;
    jle done;
    push ret, TRUE;
done:
)

var numbers, [-3, 0, 7, 2];
var index, slices.IndexFunc(numbers, @positive);
var largest, slices.Max(numbers);
print index, largest;  // 2 7
```

Function signatures can use slices such as `[]int`, `rune`, `byte`, `error`,
and exported Go types such as `time.Time` and `*bytes.Buffer`. A function
declared to return `rune` or `byte` converts an integer passed to `push ret`
to that width.

Go infers generic type arguments from the operands. You can store one
result with `var` or `call`, or several with `var [index, found], ...;`.
To provide explicit type arguments, put them between the Go function name
and its operands. Supply the leading arguments and let Go infer the rest,
or specify all of them. The compiler checks the generic constraints.

```asm2
var zero, cmp.Or[int]();
var scores, [4, 12, 21];
var peak, slices.Max[[]int](scores);
var [index, ok], slices.BinarySearch[[]int, int](scores, 12);
print zero, peak, index, ok;  // 0 21 1 true
```

The [closures example](examples/closures.asm2) passes a capturing predicate
to `slices.IndexFunc` with both full and partial type arguments.

When a Go parameter requires a slice, an asm2 array variable supplies a view of its
storage. An operation like `slices.Sort(numbers);` changes the original
array. Use `var copyOfNumbers, slices.Clone(numbers);` for a separate copy.

The [ranking example](examples/callbacks.asm2) uses the same asm2 comparator
to sort and search a slice, then formats the results with buffer methods.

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

## Inline Go

Use `, run;` for Go statements inside the current function and `, declare;`
at the top level for package declarations such as types, methods and functions.
Both forms accept ordinary Go imports, including grouped and renamed imports.
The compiler collects imports into the generated Go file.

```asm2
alias str, "strings";
"""
import "fmt"
func upper(s string) string { return {str}.ToUpper(s) }
""", declare;

var greeting, "hello";
"""
message := upper(greeting)
""", run;
"""
greeting = message + "!"
fmt.Println(greeting)
""", run;
say greeting;
```

Go locals remain visible to later Go blocks in the same scope. Wrap statements
in explicit Go braces for a private scope. Declare shared values in asm2 so
both languages can refer to them. Standard Go scope, types and argument counts
apply. Each fragment must be complete in its context. The compiler supplies
`package main` and the entry point.

Use `{alias}.Member` or `alias.Member` for an asm2 package alias. Strings
and comments are left alone. Standard library packages with unique short
names are available directly. Other dependencies must be resolvable from
the project's Go module. Raylib and raygui have built-in short paths.

```asm2
alias rl, "raylib";
alias gui, "raygui";
"""
{rl}.InitWindow(480, 240, "asm2")
defer {rl}.CloseWindow()
for !{rl}.WindowShouldClose() {
    {rl}.BeginDrawing()
    {rl}.ClearBackground({rl}.RayWhite)
    {gui}.Button({rl}.NewRectangle(140, 92, 200, 56), "Hello")
    {rl}.EndDrawing()
}
""", run;
```

Run the [click counter](examples/raygui.asm2) with `go run . run examples/raygui.asm2`.

**Only run trusted asm2 source.** Inline Go runs with the program's full
permissions. Blocks accept literal source only.

Use `go run . run path/to/main.asm2 -- arg1 arg2` to pass program arguments.
The [Ink entry point](examples/ink/main.asm2) reads them using `skip` on
`system.Args` and matches the resulting argument list.

## Word parsing and writing a language

Try the [Ink interpreter](examples/ink/main.asm2) with
`go run . run examples/ink`. Edit [demo.ink](examples/ink/demo.ink) to change
its input. You can also run `go run . run examples/ink/demo.ink`.
[Ink](examples/ink/README.md) has typed variables, arithmetic, comparisons,
conditionals, loops and recursive functions.

```text
let greeting = "Hello from Ink!";
say greeting;
repeat 3 -> "tick";
```

### Search for a word

```asm2
var source, "let x = 42;";
parse ifparse, "x", is, in, source; then_do, Token;
print "No x found";
jmp done;
Token:
    print "Found x";
done:
```

The short form is `ifparse "x", in, source; then_do Token;`. Both forms
jump to an ordinary asm2 label on success. On failure execution continues
after `then_do`. The match is case-sensitive and covers a whole token.
Searching for `"x"` skips `xylophone`, comments and the quoted string
literal `"x"`. The existing `parse doc, text;` instruction reads AON.

### Match a grammar rule

Scan once and reuse the tokens to avoid scanning the input for every rule.

```asm2
var tokens, Document{};
var pos, 0;
var name, "";
var number, "";
var index, 0;
tokenize tokens, "let score = 42;";

ifparse "let", .word, "=", .integer, ";", at, tokens, pos; then_do bind;
print "Expected a declaration";
jmp done;
bind:
    add index, pos, 1;
    get name, tokens, index, "text";
    add index, pos, 3;
    get number, tokens, index, "value";
    print name, number;
    add pos, 5;
done:
```

- `in, tokens` searches anywhere for the first consecutive match. Add an
  integer destination as in `in, tokens, found` to save its zero-based
  start index. A miss leaves the destination unchanged.
- `at, tokens, pos` tests only the given zero-based position. Negative
  and past-end positions miss. The parser controls when to advance, so
  different rules can try the same input without backtracking.
- String patterns match original spellings. Atom patterns match kinds.
  The scanner emits `.word`, `.integer`, `.float`, `.string`, `.symbol` and
  a final `.eof`. The wildcard `.any` matches one non-EOF token.
  `countof` includes the EOF token.
- Define new kinds by reclassifying tokens. For example,
  `set tokens, .keyword, pos, "kind";` lets a later rule match `.keyword`.

### Tokenization and errors

```asm2
var tokens, Document{};
var err, nil;
try err, tokenize tokens, "value === 10", "demo.lang", "==", "===", "->";
cmp err, nil;
jne failed;
var line, 0;
get line, tokens, 1, "line";
print line;
jmp done;
failed:
    print err;
done:
```

The filename is optional and identifies the input in diagnostics. Use
`readfile` to read a file before tokenizing. Additional arguments define
multi-character ASCII punctuation operators. The longest adjacent match
wins. The scanner uses Go-style Unicode identifiers, numbers, double-quoted
and backtick strings. It skips whitespace, `//` and `/* ... */` comments.
Other punctuation forms individual tokens by default. A minus sign is a
separate token before a number.

Each token is a Document object with `kind` (Atom), `text` (raw spelling),
`value` (decoded string or original spelling), one-based `line` and
`column`, and zero-based byte `offset`. Numeric values stay strings until
your interpreter converts them. Use `try err, tokenize ...` to recover
from lexical errors without replacing the previous token list. An inline
string search exits on lexical errors, like a bare `tokenize`.

## Custom tokens, lexical analysis and type checking

```asm2
token x, 10;
token say, "emit";
var tokens, Document{};
var plan, Document{};
lex tokens, "emit 10 + 2;", "sample.ink", x, say;
staticly_analyze plan, tokens;

var n, 0;
get n, tokens, 1, "value";
print n; // 10
```

- `token x, 10;` declares a Document with `name`, `kind` (`.x`), typed
  `value`, `text`, `file`, `line`, `column` and byte `offset`. The location
  points to the declaration's name. Use `get` to read its fields.
- `lex` scans the source into a Document array. The optional first string
  after the source names the input. Subsequent arguments can be token
  declarations or punctuation operators. Each rule matches one complete
  spelling. Duplicate rules and invalid spellings produce errors.
  The lexer recognizes `==`, `!=`, `<=`, `>=`, `->`, `&&` and `||` by default.
- Matched tokens use the custom name, kind and value, retain their original
  kind as `base`, and point to the occurrence in the input. For example,
  `ifparse .x, at, tokens, 1; then_do found;` matches the integer above.
  These are language tokens, with no trained vocabulary or subword model.
- `staticly_analyze plan, tokens;` checks the [Ink grammar](examples/ink/README.md)
  and produces a typed instruction list without executing it. Token names
  such as `say`, `let` and `while` can define alternative keyword spellings.
  Other custom kinds use the original lexical kind during analysis.
  For a different grammar, pass your own callbacks as shown below.
- Prefix either operation with `try err,` to handle errors. A failed
  operation preserves its destination. Use `asm2 check file.ink` or
  `compiler.CheckInk(file, source)` to check a file with the demo dialect.

## Writing your own analyzer

`staticly_analyze` runs one or more ordinary asm2 functions or closures.
Each pass accepts one Document and returns a Document. The first gets
a copy of the token list, and each later pass gets the preceding result.
You decide how to represent a syntax tree, a symbol table or a checked
program. Only the final successful result replaces the destination.

```asm2
fn parseSize[Document input] -> Document (
    var t, Document{};
    get t, input, 0;
    ifparse "size", .any, .eof, at, input, 0; then_do parsed;
    reject t, "expected size followed by a value";
parsed:
    get t, input, 1;
    push ret, t;
)

fn checkSize[Document t] -> Document (
    var kind, .word;
    get kind, t, "kind";
    cmp kind, .integer;
    je valid;
    reject t, "size requires an integer";
valid:
    push ret, t;
)

var words, Document{};
var size, Document{};
var err, nil;
lex words, "size 12", "layout.txt";
try err, staticly_analyze size, words, @parseSize, @checkSize;
cmp err, nil;
jne failed;
var text, "";
get text, size, "text";
say text;
jmp done;
failed:
say err;
done:
```

Changing the input to `size small` reports
`layout.txt:1:6: size requires an integer`. Use `reject token, message;`
to stop the pipeline with a positioned error. A failed document operation
also stops the pass unless handled with its own `try`. Passes are ordinary
program code. Changes to captured variables and external files persist.

The two-operand form still selects Ink for compatibility. Custom passes
replace the entire Ink pipeline. Try `go run . run examples/chant` for
[a separate grammar and checker](examples/chant/main.asm2), or read
[Ink's grammar and type rules](examples/ink/grammar.asm2).

## VS Code and the language server

The [VS Code extension](editors/vscode) recognizes `.asm2` source, validates `.aon` data files and checks `.ink` syntax and types.
It includes TextMate highlighting, compiler diagnostics for unsaved edits,
completion, hover help, go-to-definition, find references and symbol search.
Open a trusted project folder to index unopened files. Completion and
navigation follow the import graph. Go-to-definition also opens quoted
imports. Workspace symbol search covers all indexed projects.

The server treats files without importers as entry points. It checks each
affected entry against unsaved buffers, reports the first compiler error
per entry and clears resolved errors. It watches file changes in the
workspace and skips hidden directories, `vendor` and `node_modules` when
scanning. Explicit imports can still load files outside that scan.

To build and install for the current machine, use Go, Node.js 22 and the
VS Code command-line launcher.

```sh
cd editors/vscode
npm ci --ignore-scripts
npm test
npm run package
code --install-extension ./asm2.vsix
```

Reload the VS Code window after upgrading. Set `asm2.serverPath` to the
absolute path to a custom CLI if you prefer a local build. Other LSP editors
can launch `asm2 lsp` over standard input and output. The server accepts
full-document synchronization and reports UTF-16 positions.

## Play Glowroot

Run `go run . run examples/glowroot` to explore a mining and building sandbox
written in asm2 and raylib. Use A/D to walk, Space to jump and H for help.
Craft three lanterns and hang them at least 10m underground. Choose from three AON
world slots. Each autosaves every minute of active play. Press M to save
and return to the menu, F5 to save now or F9 to reload the current world.

[Game guide and source](examples/glowroot/README.md) · [Entry point](examples/glowroot/main.asm2)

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
