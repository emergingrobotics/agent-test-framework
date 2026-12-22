package lru

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *fakeClock { return &fakeClock{t: time.Unix(1_700_000_000, 0)} }
func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}
func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	f.t = f.t.Add(d)
	f.mu.Unlock()
}

type ev struct {
	K string
	V int
	R Reason
}

func recorder[V any](c *Cache[string, int]) *[]ev {
	var mu sync.Mutex
	got := &[]ev{}
	c.OnEvict(func(k string, v int, r Reason) {
		mu.Lock()
		*got = append(*got, ev{k, v, r})
		mu.Unlock()
	})
	return got
}

func TestOracleBasicPutGet(t *testing.T) {
	c := New[string, int](2, 0, nil)
	c.Put("a", 1)
	c.Put("b", 2)
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Fatalf("Get(a) = %v, %v", v, ok)
	}
	if _, ok := c.Get("zz"); ok {
		t.Fatal("Get of unknown key hit")
	}
	if c.Len() != 2 {
		t.Fatalf("Len = %d", c.Len())
	}
}

func TestOracleCapacityEvictsLRU(t *testing.T) {
	c := New[string, int](2, 0, nil)
	got := recorder[int](c)
	c.Put("a", 1)
	c.Put("b", 2)
	c.Get("a") // a is now most recent
	c.Put("c", 3)
	if _, ok := c.Get("b"); ok {
		t.Fatal("b should have been evicted")
	}
	want := []ev{{"b", 2, Capacity}}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("evictions %v, want %v", *got, want)
	}
	if k := c.Keys(); !reflect.DeepEqual(k, []string{"c", "a"}) {
		t.Fatalf("Keys = %v", k)
	}
}

func TestOracleReplaceIsNotEviction(t *testing.T) {
	c := New[string, int](2, 0, nil)
	got := recorder[int](c)
	c.Put("a", 1)
	c.Put("a", 2)
	if v, _ := c.Get("a"); v != 2 {
		t.Fatalf("Get(a) = %d", v)
	}
	if len(*got) != 0 || c.Len() != 1 {
		t.Fatalf("evictions %v len %d", *got, c.Len())
	}
}

func TestOracleReplaceRefreshesRecency(t *testing.T) {
	c := New[string, int](2, 0, nil)
	c.Put("a", 1)
	c.Put("b", 2)
	c.Put("a", 10)
	c.Put("c", 3) // evicts b, not a
	if _, ok := c.Get("a"); !ok {
		t.Fatal("a evicted although refreshed by Put")
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("b survived")
	}
}

func TestOracleExpiryBoundary(t *testing.T) {
	clk := newClock()
	c := New[string, int](4, 10*time.Second, clk.Now)
	got := recorder[int](c)
	c.Put("a", 1)
	clk.Advance(10*time.Second - time.Nanosecond)
	if _, ok := c.Get("a"); !ok {
		t.Fatal("expired one nanosecond early")
	}
	clk.Advance(time.Nanosecond)
	if _, ok := c.Get("a"); ok {
		t.Fatal("still live at exactly T+ttl")
	}
	if want := []ev{{"a", 1, Expired}}; !reflect.DeepEqual(*got, want) {
		t.Fatalf("evictions %v, want %v", *got, want)
	}
}

func TestOracleGetDoesNotRefreshTTL(t *testing.T) {
	clk := newClock()
	c := New[string, int](4, 10*time.Second, clk.Now)
	c.Put("a", 1)
	clk.Advance(6 * time.Second)
	c.Get("a")
	clk.Advance(6 * time.Second)
	if _, ok := c.Get("a"); ok {
		t.Fatal("Get must not restart the TTL")
	}
}

func TestOraclePutRestartsTTL(t *testing.T) {
	clk := newClock()
	c := New[string, int](4, 10*time.Second, clk.Now)
	c.Put("a", 1)
	clk.Advance(6 * time.Second)
	c.Put("a", 2)
	clk.Advance(6 * time.Second)
	if v, ok := c.Get("a"); !ok || v != 2 {
		t.Fatal("Put must restart the TTL")
	}
}

func TestOracleExpiredEvictedBeforeLRU(t *testing.T) {
	clk := newClock()
	c := New[string, int](3, 10*time.Second, clk.Now)
	got := recorder[int](c)
	c.Put("old1", 1)
	c.Put("old2", 2)
	clk.Advance(5 * time.Second)
	c.Put("fresh", 3)
	clk.Advance(6 * time.Second) // old1, old2 expired; fresh live
	c.Put("new", 4)              // over capacity -> purge expired only; no Capacity eviction
	want := []ev{{"old1", 1, Expired}, {"old2", 2, Expired}}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("evictions %v, want %v", *got, want)
	}
	if k := c.Keys(); !reflect.DeepEqual(k, []string{"new", "fresh"}) {
		t.Fatalf("Keys = %v", k)
	}
}

func TestOracleNoPurgeUnlessOverCapacity(t *testing.T) {
	clk := newClock()
	c := New[string, int](3, 10*time.Second, clk.Now)
	got := recorder[int](c)
	c.Put("a", 1)
	clk.Advance(11 * time.Second)
	c.Put("b", 2) // not over capacity: a stays (expired) until something looks at it
	if len(*got) != 0 {
		t.Fatalf("Put under capacity evicted %v", *got)
	}
	if n := c.Len(); n != 1 {
		t.Fatalf("Len = %d, want 1", n)
	}
	if want := []ev{{"a", 1, Expired}}; !reflect.DeepEqual(*got, want) {
		t.Fatalf("evictions %v, want %v", *got, want)
	}
}

func TestOracleDeleteSemantics(t *testing.T) {
	clk := newClock()
	c := New[string, int](4, 10*time.Second, clk.Now)
	got := recorder[int](c)
	c.Put("a", 1)
	c.Put("b", 2)
	if !c.Delete("a") {
		t.Fatal("Delete(live) = false")
	}
	if c.Delete("a") || c.Delete("nope") {
		t.Fatal("Delete of missing key = true")
	}
	clk.Advance(10 * time.Second)
	if c.Delete("b") {
		t.Fatal("Delete(expired) = true")
	}
	want := []ev{{"a", 1, Deleted}, {"b", 2, Expired}}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("evictions %v, want %v", *got, want)
	}
}

func TestOracleKeysOrderAndNoRecencyChange(t *testing.T) {
	c := New[string, int](3, 0, nil)
	c.Put("a", 1)
	c.Put("b", 2)
	c.Put("c", 3)
	c.Get("a")
	if k := c.Keys(); !reflect.DeepEqual(k, []string{"a", "c", "b"}) {
		t.Fatalf("Keys = %v", k)
	}
	c.Keys()
	c.Len()
	c.Put("d", 4) // b is still LRU
	if _, ok := c.Get("b"); ok {
		t.Fatal("Keys/Len changed recency")
	}
}

func TestOracleExpiredCallbacksLRUFirst(t *testing.T) {
	clk := newClock()
	c := New[string, int](5, time.Second, clk.Now)
	got := recorder[int](c)
	c.Put("x", 1)
	c.Put("y", 2)
	c.Put("z", 3)
	c.Get("x") // order MRU->LRU: x z y
	clk.Advance(time.Second)
	if n := c.Len(); n != 0 {
		t.Fatalf("Len = %d", n)
	}
	want := []ev{{"y", 2, Expired}, {"z", 3, Expired}, {"x", 1, Expired}}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("evictions %v, want %v", *got, want)
	}
}

func TestOracleCallbackMayReenter(t *testing.T) {
	c := New[string, int](1, 0, nil)
	var seen atomic.Int32
	c.OnEvict(func(k string, v int, r Reason) {
		// Re-entrant calls must not deadlock.
		c.Len()
		c.Get(k)
		seen.Add(1)
	})
	done := make(chan struct{})
	go func() {
		c.Put("a", 1)
		c.Put("b", 2)
		c.Delete("b")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock: callback was run while holding the lock")
	}
	if seen.Load() != 2 {
		t.Fatalf("callbacks ran %d times, want 2", seen.Load())
	}
}

func TestOracleCallbackBeforeReturn(t *testing.T) {
	c := New[string, int](1, 0, nil)
	var n atomic.Int32
	c.OnEvict(func(string, int, Reason) { n.Add(1) })
	c.Put("a", 1)
	c.Put("b", 2)
	if n.Load() != 1 {
		t.Fatal("callback had not run when Put returned")
	}
}

func TestOracleNewPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("New(0) did not panic")
		}
	}()
	New[string, int](0, 0, nil)
}

func TestOracleConcurrent(t *testing.T) {
	clk := newClock()
	c := New[string, int](64, time.Second, clk.Now)
	var evicted atomic.Int64
	c.OnEvict(func(string, int, Reason) { evicted.Add(1) })
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				k := fmt.Sprintf("k%d", (g*7+i)%200)
				switch i % 5 {
				case 0, 1:
					c.Put(k, i)
				case 2:
					c.Get(k)
				case 3:
					c.Delete(k)
				case 4:
					if i%100 == 4 {
						clk.Advance(100 * time.Millisecond)
					}
					c.Len()
				}
			}
		}(g)
	}
	wg.Wait()
	if n := c.Len(); n > 64 {
		t.Fatalf("Len %d over capacity", n)
	}
	if len(c.Keys()) != c.Len() {
		t.Fatal("Keys and Len disagree")
	}
}
