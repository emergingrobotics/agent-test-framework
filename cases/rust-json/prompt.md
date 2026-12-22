This folder is the Rust library crate `minijson` (see Cargo.toml). Implement it in
./src/lib.rs (relative paths only). The build has no network: standard library only, no
dependencies. Hidden integration tests use exactly this public API:

```rust
#[derive(Debug, Clone, PartialEq)]
pub enum Value {
    Null,
    Bool(bool),
    Number(f64),
    String(String),
    Array(Vec<Value>),
    /// Members in input order.
    Object(Vec<(String, Value)>),
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ParseError {
    /// Byte offset in the input where the error was detected.
    pub pos: usize,
}

pub fn parse(input: &str) -> Result<Value, ParseError>;
pub fn to_string(value: &Value) -> String;
```

`parse` accepts exactly the JSON text grammar of RFC 8259 and rejects everything else:

- One value of any type at the top level, with optional whitespace around it. Whitespace
  is only space, tab, line feed and carriage return. Anything after the value is an error.
- Numbers: `-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?`. No leading `+`, no leading
  zeros, no bare `.5` or `5.`, no `NaN`/`Infinity`. A number whose value is out of the f64
  range (it parses to infinity) is an error.
- Strings: no raw control characters (U+0000 to U+001F); escapes are exactly `\" \\ \/ \b
  \f \n \r \t \uXXXX` (hex in either case). A `\u` high surrogate must be followed by a
  `\u` low surrogate and the pair decodes to one character; an unpaired surrogate of
  either kind is an error.
- Literals `true`, `false`, `null` are lowercase only.
- No trailing commas, no comments, no single quotes.
- An object with a duplicate key (after decoding escapes) is an error.
- Nesting deeper than 128 arrays/objects is an error (depth 128 is allowed: `[[...]]`
  with 128 brackets parses; with 129 it does not). It must not overflow the stack.

The `pos` in `ParseError` is not tested; return your best position.

`to_string` writes canonical compact JSON:

- No whitespace anywhere. Objects keep member order. Arrays and objects as `[...]`/`{...}`.
- Strings escape `"` as `\"`, `\` as `\\`, and U+0008, U+0009, U+000A, U+000C, U+000D as
  `\b \t \n \f \r`; every other character below U+0020 as `\u00XX` with lowercase hex.
  Everything else, including `/` and all non-ASCII characters, is written as itself.
- Numbers: if the value is finite, has no fractional part and its absolute value is less
  than 1e15, write it as an integer with no decimal point and no exponent (`-0.0` is
  written `0`). Otherwise write Rust's `format!("{}", f)` for the f64, which is the
  shortest representation that round-trips.

Write your own tests and run `cargo test --offline` before finishing.
