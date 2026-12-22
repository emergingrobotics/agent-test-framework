This folder is a Rust crate named `pi` (see Cargo.toml). Implement the binary in
./src/main.rs (relative paths only; never an absolute path).

The build has no network access: use only the Rust standard library, no external crates,
and do not add dependencies to Cargo.toml.

Behavior of the `pi` binary:

- `pi` with no argument prints pi to exactly 50 digits after the decimal point.
- `pi N`, where N is a whole number from 1 to 1000, prints pi to exactly N digits after
  the decimal point.
- Digits are truncated, not rounded. Output is a single line `3.<N digits>` followed by a
  newline, and nothing else on stdout. Exit status 0.
- Any other argument (not a number, 0, more than 1000, or more than one argument) prints an
  error message to stderr, prints nothing on stdout, and exits with status 2.

`pi 1000` must finish in under 5 seconds in a debug build. Build and test it with
`cargo run --offline -- 100` before finishing.
