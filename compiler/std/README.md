# asm2 standard library

Import a module once per project. Its keywords become ordinary instructions.
The first operand always names a **new variable**. Each table lists the
remaining operands in order. List inputs can be arrays or slices.

```asm2
import "std/list";
import "std/math";
import "std/text";

span values, 1, 6;
mean avg, values;
upper label, "average";
say label, avg; // AVERAGE 3
```

See [the sensor report](../../examples/statistics.asm2) for a complete program.

## std/list

List outputs are independent shallow copies. Indices start at zero.

| Instruction | Inputs | Result |
| --- | --- | --- |
| `indices` | count | Integers from 0 up to but excluding count |
| `span` | start, stop | Integers from start up to but excluding stop, empty if stop ≤ start |
| `length` | xs | Number of elements |
| `contains` | xs, value | Whether the value occurs |
| `indexof` | xs, value | First matching index or -1 |
| `occurrences` | xs, value | Number of matches |
| `sameitems` | xs, ys | Whether lengths, order and elements agree |
| `issorted` | xs | Whether the values are in ascending order, allowing ties |
| `firstof`, `lastof` | xs, fallback | First or last item, or fallback for an empty list |
| `copylist` | xs | Copy in original order |
| `reversed` | xs | Copy in reverse order |
| `sorted` | xs | Ascending copy |
| `unique` | xs | Sorted distinct elements |
| `without` | xs, value | All items except matches, in original order |
| `take`, `skip` | xs, count | Keep or discard the first count items, clamping count to the list length and zero |
| `concat` | xs, ys | All items of xs followed by all items of ys |
| `prepend`, `appenditem` | xs, value | Insert at the front or back |
| `insertat` | xs, index, value | Insert before index, allowing index equal to length |
| `removeat` | xs, index | Remove the item at index |

An invalid insertion or removal index causes a runtime bounds error.
Sorting requires ordered values. Equality searches require comparable values.

## std/math

| Instruction | Inputs | Result |
| --- | --- | --- |
| `square`, `absval` | x | Square or absolute value |
| `squares` | xs | A list of squared elements |
| `clamp` | x, low, high | Value limited to the inclusive interval, assuming low ≤ high |
| `minimum`, `maximum` | xs | Smallest or largest item in a **nonempty** ordered list |
| `sum`, `product` | xs | Total or product, with empty results 0 and 1 respectively |
| `mean`, `median` | xs | Arithmetic mean or middle value, averaging the middle pair for even lengths |
| `variance`, `stddev` | xs | Population variance or population standard deviation |
| `gcd`, `lcm` | a, b | Greatest common divisor or least common multiple of two integers |
| `power` | base, exponent | Floating-point power |
| `sqrt` | x | Floating-point square root |
| `round`, `floor`, `ceil` | x | Nearest integer (ties away from zero), next lower or next higher integer, returned as a float |
| `lerp` | a, b, t | Floating-point interpolation using a + (b − a) × t, allowing extrapolation |

Mean, median, variance and standard deviation return floats and give NaN for
empty lists. Calling minimum or maximum on an empty list raises a runtime
error. Integer arithmetic has Go's machine integer overflow behavior.
Both gcd and lcm return zero for two zero inputs.

## std/text

| Instruction | Inputs | Result |
| --- | --- | --- |
| `trim` | text | Remove surrounding whitespace |
| `words` | text | Split on whitespace, skipping empty words |
| `normalize` | text | Lowercase words separated by single spaces |
| `lower`, `upper` | text | Unicode lowercase or uppercase |
| `hastext` | text, part | Whether part occurs |
| `startswith`, `endswith` | text, part | Whether part matches the beginning or end |
| `stripprefix`, `stripsuffix` | text, part | Remove one matching prefix or suffix |
| `replaceall` | text, old, new | Replace all non-overlapping matches |
| `counttext` | text, part | Count non-overlapping matches |
| `findtext` | text, part | First byte offset or -1 |
| `splittext` | text, separator | Split on the literal separator, keeping empty fields for nonempty separators |
| `jointext` | strings, separator | Join a list of strings |
| `repeattext` | text, count | Repeat a nonnegative number of times |
| `quoted` | text | Go-style escaped string including double quotes |
| `lines` | text | Split at LF, CRLF or CR, keeping empty fields |
| `nonblank` | text | Lines containing non-whitespace characters, preserving their original spacing |
| `charcount` | text | Count Unicode code points |
| `reversetext` | text | Reverse Unicode code points |
| `padleft`, `padright` | text, width | Add spaces to reach a minimum width in code points |

A code point can be part of a larger visible character. For example,
reversing combining marks separately can change their appearance.
