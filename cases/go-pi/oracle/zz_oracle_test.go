package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

const want = "3.14159265358979323846264338327950288419716939937510"

func captureMain(t *testing.T) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { var b bytes.Buffer; io.Copy(&b, r); done <- b.String() }()
	func() {
		defer func() { os.Stdout = old; w.Close() }()
		main()
	}()
	return <-done
}

func TestOraclePiValue(t *testing.T) {
	got := strings.TrimRight(captureMain(t), "\n")
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestOracleExactFormat(t *testing.T) {
	got := captureMain(t)
	if got != want+"\n" {
		t.Fatalf("output must be exactly one line %q plus newline; got %q", want, got)
	}
}
