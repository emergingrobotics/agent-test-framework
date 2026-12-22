This folder is the Rust library crate `calc` (see Cargo.toml). Implement it in
./src/lib.rs (relative paths only). The build has no network: standard library only, no
dependencies. Hidden integration tests use exactly this public API:

```rust
use std::collections::HashMap;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Error {
    /// A character that cannot start any token, at byte offset `pos`.
    UnexpectedChar { pos: usize, ch: char },
    /// A well-formed token where the grammar does not allow it, at its starting byte offset.
    UnexpectedToken { pos: usize },
    /// The input ended where an operand or ')' was required.
    UnexpectedEnd,
    /// An identifier not present in `vars`.
    UnknownVariable(String),
    DivisionByZero,
    NegativeExponent,
    /// Any i64 overflow, including an integer literal that does not fit in i64.
    Overflow,
}

pub fn eval(src: &str, vars: &HashMap<String, i64>) -> Result<i64, Error>;
```

Language:

```
expr   := term   (('+' | '-') term)*
term   := unary  (('*' | '/' | '%') unary)*
unary  := '-' unary | power
power  := atom ('^' unary)?
atom   := INTEGER | IDENT | '(' expr ')'
INTEGER:= [0-9]+
IDENT  := [A-Za-z_][A-Za-z0-9_]*
```

- Spaces, tabs and newlines between tokens are ignored. Anything else that does not start
  a token is `UnexpectedChar` (report the first such character by byte offset; the input
  may contain non-ASCII text).
- `+ - * / %` are left-associative. `^` is right-associative and binds tighter than unary
  minus: `-2^2` is -4, `2^3^2` is 512, `2^-1` is a `NegativeExponent` error.
- `/` truncates toward zero and `%` takes the sign of the dividend (Rust's `i64`
  semantics). Division or remainder by zero is `DivisionByZero`. All arithmetic is
  checked: overflow anywhere is `Overflow` (including `i64::MIN / -1` and `-` applied to
  `i64::MIN`). `x^0` is 1 for every x, including 0.
- Tokenize the whole input before parsing: an `UnexpectedChar` anywhere in the input is
  reported in preference to any parse error.
- Parse the whole input before evaluating. A syntax error is reported in preference to any
  evaluation error, and the syntax error reported is the first one a left-to-right
  recursive-descent parser meets. Evaluation runs only on a syntactically valid input,
  left to right, and reports the first evaluation error it meets.
- An integer literal that does not fit in i64 is `Overflow` at evaluation time (so
  `9223372036854775808` is `Overflow`, and so is `-9223372036854775808`, because the
  literal is parsed before the minus is applied).
- An empty or whitespace-only input is `UnexpectedEnd`. Trailing tokens after a complete
  expression, such as the `2` in `1 2` or the `)` in `1)`, are `UnexpectedToken` at that
  token's offset.

Write your own tests and run `cargo test --offline` before finishing.
