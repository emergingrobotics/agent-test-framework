// Package ring is a bounded, concurrent FIFO ring buffer.
package ring

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrCapacity = errors.New("ring: capacity must be at least 1")
	ErrFull     = errors.New("ring: buffer is full")
	ErrEmpty    = errors.New("ring: buffer is empty")
	ErrClosed   = errors.New("ring: buffer is closed")
)

// Buffer is a fixed-capacity FIFO queue. All methods are safe for concurrent use.
type Buffer[T any] struct {
	mu     sync.Mutex
	buf    []T
	head   int // index of the oldest item
	n      int // number of items
	closed bool
	notify chan struct{} // closed and replaced whenever an item arrives or the buffer closes
}

// New returns an empty buffer that holds up to capacity items, or ErrCapacity if
// capacity < 1.
func New[T any](capacity int) (*Buffer[T], error) {
	if capacity < 1 {
		return nil, ErrCapacity
	}
	return &Buffer[T]{buf: make([]T, capacity), notify: make(chan struct{})}, nil
}

func (b *Buffer[T]) wake() {
	close(b.notify)
	b.notify = make(chan struct{})
}

// Push appends v as the newest item. It returns ErrClosed if the buffer is closed, and
// ErrFull, leaving the buffer unchanged, if it is full.
func (b *Buffer[T]) Push(v T) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return ErrClosed
	}
	if b.n == len(b.buf) {
		return ErrFull
	}
	b.buf[(b.head+b.n)%len(b.buf)] = v
	b.n++
	b.wake()
	return nil
}

// PushOverwrite appends v as the newest item. If the buffer is full it first drops the
// oldest item and returns it with dropped=true. It returns ErrClosed (and drops nothing)
// if the buffer is closed.
func (b *Buffer[T]) PushOverwrite(v T) (old T, dropped bool, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return old, false, ErrClosed
	}
	if b.n == len(b.buf) {
		old, dropped = b.popLocked(), true
	}
	b.buf[(b.head+b.n)%len(b.buf)] = v
	b.n++
	b.wake()
	return old, dropped, nil
}

func (b *Buffer[T]) popLocked() T {
	var zero T
	v := b.buf[b.head]
	b.buf[b.head] = zero // do not keep a reference to a popped item
	b.head = (b.head + 1) % len(b.buf)
	b.n--
	return v
}

// Pop removes and returns the oldest item, or ErrEmpty if there is none. Items still
// in a closed buffer can be popped.
func (b *Buffer[T]) Pop() (T, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.n == 0 {
		var zero T
		return zero, ErrEmpty
	}
	return b.popLocked(), nil
}

// Peek returns the oldest item without removing it, or ErrEmpty.
func (b *Buffer[T]) Peek() (T, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.n == 0 {
		var zero T
		return zero, ErrEmpty
	}
	return b.buf[b.head], nil
}

// PopWait removes and returns the oldest item, waiting until one is available. It
// returns ctx.Err() if ctx is done first, and ErrClosed once the buffer is closed and
// empty. Each item is delivered to exactly one caller.
func (b *Buffer[T]) PopWait(ctx context.Context) (T, error) {
	for {
		b.mu.Lock()
		if b.n > 0 {
			v := b.popLocked()
			b.mu.Unlock()
			return v, nil
		}
		if b.closed {
			b.mu.Unlock()
			var zero T
			return zero, ErrClosed
		}
		ch := b.notify
		b.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
}

// Len returns the number of items in the buffer.
func (b *Buffer[T]) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.n
}

// Cap returns the buffer's capacity.
func (b *Buffer[T]) Cap() int { return len(b.buf) }

// Snapshot returns a copy of the items, oldest first. The caller may modify it freely.
func (b *Buffer[T]) Snapshot() []T {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]T, b.n)
	for i := range out {
		out[i] = b.buf[(b.head+i)%len(b.buf)]
	}
	return out
}

// Close marks the buffer closed: later pushes fail with ErrClosed, and waiting PopWait
// calls return ErrClosed once the buffer is empty. Close is idempotent.
func (b *Buffer[T]) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.closed = true
		b.wake()
	}
}
