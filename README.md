# asm2

asm2 is a statically typed programming language that feels a bit like writing
assembly. You write instructions, labels, and jumps. The compiler translates
them into Go, so you can use Go packages and build standalone executables.

> **Project status — Complete**
>
> This was an AI-generated project. I’m done working on it and will be
> archiving this repository. I don’t plan to release any updates anytime soon.
>
> Feel free to fork the repository, take the source code, and make it your own.
> The project is available under the [MIT License](LICENSE).

## Try it

You’ll need the Go toolchain specified in [go.mod](go.mod). From the
repository root, run the [factorial example](examples/control.asm2).

```sh
go run . run examples/control.asm2
```

You should see `5! = 120`. Here’s the function that does the work.

```asm2
fn factorial[int n] -> int (
    var product, 1;
loop:
    cmp n, 1;
    jle done;
    mul product, n;
    sub n, 1;
    jmp loop;
done:
    push ret, product;
)
```

Read `mul product, n;` as “multiply `product` by `n` and store the result
in `product`.” The destination comes first. When `n` reaches 1, `jle done;`
jumps out of the loop and `push ret, product;` sets the return value.

You can also combine instructions into expressions. This program takes the
three highest scores and prints their average.

```asm2
import "std/list";
import "std/math";

var scores, [40, 85, 60, 95];
take top, reversed(sorted(scores)), 3;
say top;        // [95 85 60]
say mean(top);  // 80
```

## Build and run your own program

Save the scores example as `scores.asm2`. Build the command-line tool once,
then use it to check, run, or compile the file.

```sh
go build -o asm2 .
./asm2 check scores.asm2
./asm2 run scores.asm2
./asm2 build -o scores scores.asm2
./scores
```

A successful check is silent. To see the Go code that asm2 generates, run
`./asm2 transpile scores.asm2`.

## Set up raylib and raygui in your own project

The asm2 compiler and language server use the Go module that contains your
`.asm2` file. If your game lives outside this repository, open a terminal
in your game's root folder and run these commands once. Skip `go mod init`
if your project already belongs to a Go module. The last command is only
needed if you use raygui controls.

```sh
go mod init mygame
go get github.com/gen2brain/raylib-go/raylib@v0.63.0
go get github.com/gen2brain/raylib-go/raygui@v0.63.0
```

You can then use the aliases from the [raygui example](examples/raygui.asm2).

```asm2
alias rl, "raylib";
alias gui, "raygui";
```

If VS Code still reports `go.mod file not found`, run `go env GOMOD` from
the folder containing your `.asm2` file. It should print the path to your
project's `go.mod`. Reload the VS Code window to refresh diagnostics.

## Explore the examples

| If you’re interested in… | Start here |
| --- | --- |
| Writing your own instructions | [Custom keywords, lists, and pattern matching](examples/collections.asm2) |
| Organizing a project across files | [Energy](examples/energy/main.asm2) |
| Calling Go packages | [Go standard library examples](examples/stdlib.asm2) |
| Building a language in asm2 | [Ink’s parser, interpreter, and compiler](examples/ink/README.md) |
| Writing a game in a single inline Go block | [Spark Run](examples/lol3/main.asm2) |
| Making a game with raylib | [Gap Rush](examples/gap_rush.asm2) or [Glowroot](examples/glowroot/README.md) |

### Play Spark Run

![Spark Run title screen with the mint player, red bots, and a gold spark](examples/lol3/spark-run.png)

Run `go run . run examples/lol3` on a desktop with raylib support. Press
**Space** to start, then use **WASD** or the **arrow keys** to collect ten
gold sparks and dodge the red bots. Press **P** to pause or **Space** to
try again after a round.

[The game](examples/lol3/main.asm2) starts with `alias rl, "raylib";`.
The rest is one [inline Go block](REFERENCE.md#inline-go) that calls
raylib through `{rl}`. For a smaller starting point, see the
[original moving square](examples/lol3/sketch.asm2).

## Documentation

- [Language reference](REFERENCE.md) covers syntax, types, functions, macros, Go integration, and the command-line tools.
- [Standard library reference](compiler/std/README.md) lists all 100 instructions in `std/list`, `std/math`, and `std/text`.
- [VS Code setup](REFERENCE.md#vs-code-and-the-language-server) explains how to build the extension or use the language server in another editor.
