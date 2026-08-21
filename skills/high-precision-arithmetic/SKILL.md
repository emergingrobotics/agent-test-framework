---
name: high-precision-arithmetic
description: Use when a task requires computing numeric values to many exact digits of precision in Python, beyond what float64 can represent.
---

# High-precision arithmetic in Python

`float` carries only ~15-17 significant decimal digits. For more, use one of:

- **`decimal.Decimal`** with an explicit context precision:
  `from decimal import Decimal, getcontext; getcontext().prec = 60`.
  Set precision comfortably higher than the digits you must print, then slice,
  so the final digits are not corrupted by rounding at the working boundary.
- **`math.pi` is NOT enough** — it is a float and correct only to ~15 places.

To print a constant like pi to N exact decimals, obtain it from a
sufficiently-precise source (a high-precision series/algorithm, or a library
such as `mpmath` if available) computed at precision > N, then format exactly N
digits after the decimal point on a single line with no trailing text.
