package ring

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestPushPopOrder(t *testing.T) {
	b, err := New[int](4)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if err := b.Push(i); err != nil {
			t.Fatal(err)
		}
	}
	if b.Len() != 3 || b.Cap() != 4 {
		t.Fatalf("Len %d Cap %d", b.Len(), b.Cap())
	}
	if v, _ := b.Peek(); v != 1 {
		t.Fatalf("Peek = %d", v)
	}
	if got := b.Snapshot(); !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Fatalf("Snapshot = %v", got)
	}
	for i := 1; i <= 3; i++ {
		if v, err := b.Pop(); err != nil || v != i {
			t.Fatalf("Pop = %d, %v", v, err)
		}
	}
	if _, err := b.Pop(); !errors.Is(err, ErrEmpty) {
		t.Fatalf("Pop on empty: %v", err)
	}
}

func TestFull(t *testing.T) {
	b, _ := New[string](2)
	b.Push("a")
	b.Push("b")
	if err := b.Push("c"); !errors.Is(err, ErrFull) {
		t.Fatalf("Push on full: %v", err)
	}
}

func TestNegativeCapacity(t *testing.T) {
	if _, err := New[int](-1); !errors.Is(err, ErrCapacity) {
		t.Fatalf("New(-1): %v", err)
	}
}

func TestPopWaitReady(t *testing.T) {
	b, _ := New[int](2)
	b.Push(7)
	if v, err := b.PopWait(context.Background()); err != nil || v != 7 {
		t.Fatalf("PopWait = %d, %v", v, err)
	}
}

func TestClosedPush(t *testing.T) {
	b, _ := New[int](2)
	b.Close()
	if err := b.Push(1); !errors.Is(err, ErrClosed) {
		t.Fatalf("Push after Close: %v", err)
	}
}
