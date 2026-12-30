# asm2 standard library

Import a module once per project. Its keywords become ordinary instructions.
All 100 keywords support two forms. In `mean avg, xs;`, the first
operand names a **new variable**. In `say mean(xs);`, the result goes
directly to the enclosing instruction. Tables list the inputs in order,
omitting the destination. List inputs can be arrays or slices.

```asm2
import "std/list";
import "std/math";
import "std/text";

span values, 1, 6;
mean avg, values;
upper label, "average";
say label, avg; // AVERAGE 3
say mean(takelast(values, 2)); // 4.5
say upper(initials("assembly language")); // AL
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
| `sublist` | xs, start, stop | Items at indices from start through stop − 1, clipped to valid indices |
| `takelast` | xs, count | Last count items, empty for nonpositive counts |
| `stride` | xs, step | Every step-th item starting at index zero, empty for a nonpositive step |
| `chunked` | xs, size | Groups of at most size items, keeping the final partial group. A nonpositive size gives an empty result. |
| `rotate` | xs, amount | Rotate left for positive amounts and right for negative amounts, wrapping at the ends |
| `zip` | xs, ys | Pairs of same-type elements, stopping at the shorter list |
| `positions` | xs, value | All matching zero-based indices |
| `distinct` | xs | Remove duplicates in first-occurrence order |
| `union` | xs, ys | Distinct items from xs followed by new items from ys |
| `intersection` | xs, ys | Distinct items in both lists, in first-list order |
| `difference` | xs, ys | Distinct items from xs absent from ys, in first-list order |
| `subset` | xs, ys | Whether every item of xs occurs in ys, ignoring multiplicity |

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
| `dot` | xs, ys | Floating-point dot product, NaN for unequal lengths |
| `magnitude` | xs | Euclidean vector length |
| `rms` | xs | Root mean square, NaN for an empty list |
| `hypot` | x, y | Length of a two-dimensional vector |
| `distance` | x1, y1, x2, y2 | Euclidean distance between two points |
| `percent` | part, whole | 100 × part / whole |
| `remap` | x, low, high, start, end | Linearly map x between intervals, allowing extrapolation |
| `smoothstep` | low, high, x | Cubic interpolation from 0 to 1, clamped outside the interval |
| `factorial`, `fibonacci` | n | n factorial or Fibonacci number starting at F(0) = 0, with −1 for negative n |
| `isprime` | n | Whether n is a prime integer |
| `primes` | limit | Prime integers strictly below limit |

Use a nonzero whole for percentages and low < high for interpolation.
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
| `equalfold` | left, right | Unicode case-insensitive equality |
| `wordcount` | text | Number of whitespace-separated words |
| `before`, `after` | text, separator | Text before or after the first separator. If absent, before returns the input and after returns an empty string. |
| `cleanlines` | text | List of trimmed nonblank lines |
| `numberlines` | text | Lines prefixed with 1., 2., etc. and a space |
| `indent` | text, width | Prefix each line with width spaces |
| `truncate` | text, width | First width Unicode code points, empty for a nonpositive width |
| `initials` | text | Uppercase first code point of each whitespace-separated word |
| `snakecase`, `kebabcase` | text | Normalize whitespace and case, then join words with underscores or hyphens. Punctuation remains unchanged. |

A code point can be part of a larger visible character. For example,
reversing combining marks separately can change their appearance.
