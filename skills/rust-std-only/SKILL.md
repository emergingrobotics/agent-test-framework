---
name: rust-std-only
description: Use when writing a Rust crate that must build offline with no external crates, and be tested through its public API by integration tests.
---

# Rust with std only, tested from outside

- The build has **no network**: do not add `[dependencies]`. Everything comes from `std`.
- Hidden tests live in `tests/*.rs` and use the crate as a library: `use <crate_name>::...`.
  So the crate needs a `src/lib.rs`, and every type and function the task names must be
  `pub` with exactly the given names and signatures. A binary goes in `src/main.rs` (or
  `src/bin/`), calling into the library.
- The crate name in `Cargo.toml` is what tests import; hyphens become underscores.
- Run `cargo build --offline && cargo test --offline` before finishing, and fix every
  warning that hints at a logic bug (unused results, unreachable patterns).
- Return `Result<T, E>` for errors the task describes; never `panic!`/`unwrap()` on input
  the caller controls. Derive `Debug, Clone, PartialEq` on public types so tests can compare.
- Prefer `&str`/`&[u8]` slicing with explicit indices for parsers; track positions in bytes.
