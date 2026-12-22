---
name: debugging-from-tests
description: Use when fixing bugs in existing code that has a failing or incomplete test suite: reproduce, find the root cause, fix minimally, and check for sibling bugs.
---

# Debugging from tests

1. Run the existing tests first and read every failure in full.
2. Reproduce each bug with the smallest test you can write. A passing visible suite does
   **not** mean the code is correct: assume the hidden suite covers edges the visible one
   skips (empty, full, wrap-around, concurrent use, zero and negative sizes).
3. Find the root cause before editing. Off-by-one, wrap-around index math, and a missing
   lock around a read-modify-write are the usual suspects.
4. Fix minimally; keep the public API exactly as it is.
5. After each fix, look for the same mistake elsewhere in the file (a bug in `Push` is
   often mirrored in `Pop`).
6. Run the full suite with `-race` (Go) before finishing.
