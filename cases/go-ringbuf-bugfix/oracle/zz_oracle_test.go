package ring

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func mustNew[T any](t *testing.T, n int) *Buffer[T] {
	t.Helper()
	b, err := New[T](n)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func within(t *testing.T, d time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s did not finish within %s", what, d)
	}
}

func TestOracleBasicFIFO(t *testing.T) {
	b := mustNew[int](t, 3)
	b.Push(1)
	b.Push(2)
	if v, _ := b.Pop(); v != 1 {
		t.Fatalf("Pop = %d", v)
	}
	if b.Len() != 1 {
		t.Fatalf("Len = %d", b.Len())
	}
}

func TestOracleZeroCapacity(t *testing.T) {
	for _, n := range []int{0, -1, -100} {
		if b, err := New[int](n); !errors.Is(err, ErrCapacity) || b != nil {
			t.Fatalf("New(%d) = %v, %v", n, b, err)
		}
	}
	if b, err := New[int](1); err != nil || b.Cap() != 1 {
		t.Fatalf("New(1) = %v, %v", b, err)
	}
}

func TestOracleWrapAround(t *testing.T) {
	b := mustNew[int](t, 3)
	next, want := 0, 0
	for round := 0; round < 10; round++ {
		for b.Len() < 3 {
			if err := b.Push(next); err != nil {
				t.Fatal(err)
			}
			next++
		}
		if err := b.Push(-1); !errors.Is(err, ErrFull) {
			t.Fatalf("round %d: Push on full = %v", round, err)
		}
		for i := 0; i < 2; i++ {
			v, err := b.Pop()
			if err != nil || v != want {
				t.Fatalf("round %d: Pop = %d, %v; want %d", round, v, err, want)
			}
			want++
		}
	}
}

func TestOracleSnapshotAfterWrap(t *testing.T) {
	b := mustNew[int](t, 4)
	for i := 0; i < 4; i++ {
		b.Push(i)
	}
	b.Pop()
	b.Pop()
	b.Push(4)
	b.Push(5)
	if got := b.Snapshot(); !reflect.DeepEqual(got, []int{2, 3, 4, 5}) {
		t.Fatalf("Snapshot = %v", got)
	}
	b.Pop()
	if got := b.Snapshot(); !reflect.DeepEqual(got, []int{3, 4, 5}) {
		t.Fatalf("Snapshot = %v", got)
	}
}

func TestOracleSnapshotIsACopy(t *testing.T) {
	b := mustNew[int](t, 4)
	b.Push(1)
	b.Push(2)
	s := b.Snapshot()
	s[0] = 99
	if v, _ := b.Peek(); v != 1 {
		t.Fatalf("modifying a Snapshot changed the buffer: Peek = %d", v)
	}
	s = append(s, 100)
	b.Push(3)
	if got := b.Snapshot(); !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Fatalf("Snapshot = %v", got)
	}
}

func TestOracleSnapshotEmpty(t *testing.T) {
	b := mustNew[int](t, 2)
	if got := b.Snapshot(); len(got) != 0 {
		t.Fatalf("Snapshot of empty = %v", got)
	}
}

func TestOraclePeekEmpty(t *testing.T) {
	b := mustNew[int](t, 2)
	if _, err := b.Peek(); !errors.Is(err, ErrEmpty) {
		t.Fatalf("Peek on new buffer: %v", err)
	}
	b.Push(5)
	b.Pop()
	if v, err := b.Peek(); !errors.Is(err, ErrEmpty) {
		t.Fatalf("Peek after drain = %d, %v", v, err)
	}
}

func TestOraclePushOverwrite(t *testing.T) {
	b := mustNew[int](t, 3)
	for i := 1; i <= 3; i++ {
		if _, dropped, err := b.PushOverwrite(i); dropped || err != nil {
			t.Fatalf("PushOverwrite(%d) on non-full: dropped=%v err=%v", i, dropped, err)
		}
	}
	for i := 4; i <= 8; i++ {
		old, dropped, err := b.PushOverwrite(i)
		if err != nil || !dropped || old != i-3 {
			t.Fatalf("PushOverwrite(%d) = %d, %v, %v; want %d, true, nil", i, old, dropped, err, i-3)
		}
		if b.Len() != 3 {
			t.Fatalf("Len = %d after overwrite", b.Len())
		}
	}
	if got := b.Snapshot(); !reflect.DeepEqual(got, []int{6, 7, 8}) {
		t.Fatalf("Snapshot = %v", got)
	}
	for _, want := range []int{6, 7, 8} {
		if v, err := b.Pop(); v != want || err != nil {
			t.Fatalf("Pop = %d, %v; want %d", v, err, want)
		}
	}
}

func TestOraclePushOverwriteClosed(t *testing.T) {
	b := mustNew[int](t, 1)
	b.Push(1)
	b.Close()
	if _, dropped, err := b.PushOverwrite(2); !errors.Is(err, ErrClosed) || dropped {
		t.Fatalf("PushOverwrite after Close: dropped=%v err=%v", dropped, err)
	}
	if v, err := b.Pop(); v != 1 || err != nil {
		t.Fatalf("closed buffer lost its item: %d, %v", v, err)
	}
}

func TestOracleCloseIdempotent(t *testing.T) {
	b := mustNew[int](t, 1)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("second Close panicked: %v", r)
		}
	}()
	b.Close()
	b.Close()
}

func TestOraclePopWaitDelivers(t *testing.T) {
	b := mustNew[int](t, 2)
	got := make(chan int, 1)
	go func() {
		v, err := b.PopWait(context.Background())
		if err == nil {
			got <- v
		}
	}()
	time.Sleep(20 * time.Millisecond)
	b.Push(42)
	select {
	case v := <-got:
		if v != 42 {
			t.Fatalf("PopWait = %d", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("PopWait never woke")
	}
}

func TestOraclePopWaitContext(t *testing.T) {
	b := mustNew[int](t, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	within(t, 2*time.Second, "PopWait with a deadline", func() {
		if _, err := b.PopWait(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("PopWait = %v, want DeadlineExceeded", err)
		}
	})
}

func TestOraclePopWaitClose(t *testing.T) {
	b := mustNew[int](t, 2)
	errs := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() {
			_, err := b.PopWait(context.Background())
			errs <- err
		}()
	}
	time.Sleep(30 * time.Millisecond)
	b.Close()
	for i := 0; i < 3; i++ {
		select {
		case err := <-errs:
			if !errors.Is(err, ErrClosed) {
				t.Fatalf("waiter %d: %v, want ErrClosed", i, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a PopWait did not return after Close")
		}
	}
	if b.Len() != 0 {
		t.Fatalf("Len = %d after close of empty buffer", b.Len())
	}
}

func TestOraclePopWaitDrainsBeforeClosed(t *testing.T) {
	b := mustNew[int](t, 2)
	b.Push(1)
	b.Close()
	if v, err := b.PopWait(context.Background()); v != 1 || err != nil {
		t.Fatalf("PopWait = %d, %v; want the queued item", v, err)
	}
	if _, err := b.PopWait(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("PopWait on closed empty = %v", err)
	}
}

func TestOracleExactlyOnce(t *testing.T) {
	b := mustNew[int](t, 8)
	const items, waiters = 2000, 8
	seen := make([]int, items)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < waiters; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				v, err := b.PopWait(context.Background())
				if errors.Is(err, ErrClosed) {
					return
				}
				if err != nil {
					t.Errorf("PopWait: %v", err)
					return
				}
				mu.Lock()
				seen[v]++
				mu.Unlock()
			}
		}()
	}
	var pw sync.WaitGroup
	for p := 0; p < 4; p++ {
		pw.Add(1)
		go func(p int) {
			defer pw.Done()
			for i := p; i < items; i += 4 {
				for errors.Is(b.Push(i), ErrFull) {
					_ = b.Len() // concurrent reads must be race-free
					time.Sleep(time.Microsecond)
				}
			}
		}(p)
	}
	pw.Wait()
	for b.Len() > 0 {
		time.Sleep(time.Millisecond)
	}
	b.Close()
	within(t, 5*time.Second, "waiters after Close", wg.Wait)
	for i, n := range seen {
		if n != 1 {
			t.Fatalf("item %d delivered %d times", i, n)
		}
	}
}

func TestOracleConcurrentReaders(t *testing.T) {
	b := mustNew[int](t, 16)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = b.Len()
					_ = b.Snapshot()
					_, _ = b.Peek()
				}
			}
		}()
	}
	for i := 0; i < 5000; i++ {
		b.PushOverwrite(i)
		if i%3 == 0 {
			b.Pop()
		}
	}
	close(stop)
	wg.Wait()
	if n := b.Len(); n < 0 || n > 16 {
		t.Fatalf("Len = %d", n)
	}
}
