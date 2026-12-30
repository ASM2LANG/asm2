fn factorial(n: int) -> int {
    if n <= 1 {
        return 1;
    } else {
        return n * factorial(n - 1);
    }
}

let greeting = "Hello from Ink!";
say greeting;
let i = 1;
while i <= 5 {
    print factorial(i);
    i = i + 1;
}

let score = (10 + 2) * 4 - 6 / 2;
if score % 2 != 0 {
    say "Odd score";
}
say score;
say 1.5 * 2.0;
say score >= 40;
repeat 3 -> "tick";
repeat 8 -> "hell yah";