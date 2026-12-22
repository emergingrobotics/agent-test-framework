---
name: high-precision-arithmetic
description: Use when a task needs a numeric value to many exact digits (pi, e, sqrt(2)) beyond what float64 holds, in Go or in Rust without external crates.
---

# High-precision arithmetic in Go and Rust

`float64` carries ~15-17 significant digits. For more:

## Go

Use `math/big`. `big.Float` with `SetPrec(bits)` (bits ≈ digits × 3.33 + 64 guard), or
exact integer arithmetic with `big.Int`. Never start from `math.Pi`: it is a float64.

## Rust (std only, no crates)

There is no big-number type in `std`. Compute with fixed-point integers instead:

- Machin's formula: pi = 16·atan(1/5) − 4·atan(1/239). Evaluate each `atan(1/x)` as a
  series over a big integer scaled by 10^(N+guard), stored as `Vec<u32>` limbs in base
  10^9, with only three operations needed: add/sub of two big numbers, and divide a
  big number by a small `u32`/`u64`.
- Or a spigot algorithm (Rabinowitz–Wagon) that emits decimal digits using only
  `Vec<u32>` and small integer arithmetic. Watch the "predigit" carry handling (runs of 9s).

## Both

Work with at least 10 guard digits beyond what you print, then **truncate** to the
digits required; do not round unless the task says to. Print exactly the requested
format, with no trailing text. Verify against a known prefix
(3.14159265358979323846264338327950288419716939937510…) before finishing.
