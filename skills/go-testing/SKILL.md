---
name: go-testing
description: Use when writing or fixing Go code that must pass tests, including concurrent code: table-driven tests, the race detector, deterministic time, and running tests from the shell.
---

# Testing Go code

- Run `go vet ./... && go test -race -count=1 ./...` before you say you are done.
  `-count=1` defeats the test cache; `-race` finds data races that pass by luck.
- Write table-driven tests: `tests := []struct{ name string; ... }{...}` with
  `t.Run(tc.name, ...)`.
- Never use `time.Sleep` to wait for behavior in tests. Make time injectable
  (a `func() time.Time` or a small `Clock` interface) and advance a fake clock.
- Concurrency: guard shared state with one `sync.Mutex` unless profiling says otherwise;
  hold it for the whole read-modify-write, and never call user callbacks while holding it.
- Read the exact API the task specifies (names, signatures, zero-value behavior) and
  implement exactly that; hidden tests compile against it.
- Use only the standard library unless told otherwise: the build may have no network.
