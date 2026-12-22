This folder is the Go module `example.com/ring`: a bounded, concurrent FIFO ring buffer in
./ring.go, with tests in ./ring_test.go. Users report wrong results after the buffer has
wrapped around, data races, `PopWait` calls that hang or miss their context deadline, and
trouble at the edges (sizes, empty and full buffers, closing).

The visible tests pass, but the code has several bugs. Find and fix all of them in
./ring.go (relative paths only). The documented behavior in the doc comments of ring.go is
the specification; it is correct, and hidden tests check every sentence of it, under
`go test -race`. Keep the exported API exactly as it is. Standard library only.

Add tests of your own for each bug you fix, and run `go vet ./... && go test -race ./...`
before finishing.
