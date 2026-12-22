// Package lru is a concurrent, generic LRU cache with per-entry TTL.
package lru

import (
	"container/list"
	"sync"
	"time"
)

type Reason int

const (
	Capacity Reason = iota + 1
	Expired
	Deleted
)

type entry[K comparable, V any] struct {
	key     K
	value   V
	expires time.Time
}

type eviction[K comparable, V any] struct {
	key    K
	value  V
	reason Reason
}

type Cache[K comparable, V any] struct {
	mu      sync.Mutex
	cap     int
	ttl     time.Duration
	now     func() time.Time
	ll      *list.List // front = most recent
	items   map[K]*list.Element
	onEvict func(K, V, Reason)
}

func New[K comparable, V any](capacity int, ttl time.Duration, now func() time.Time) *Cache[K, V] {
	if capacity < 1 {
		panic("lru: capacity must be >= 1")
	}
	if now == nil {
		now = time.Now
	}
	return &Cache[K, V]{cap: capacity, ttl: ttl, now: now, ll: list.New(), items: map[K]*list.Element{}}
}

func (c *Cache[K, V]) OnEvict(fn func(K, V, Reason)) {
	c.mu.Lock()
	c.onEvict = fn
	c.mu.Unlock()
}

func (c *Cache[K, V]) expired(e *entry[K, V], now time.Time) bool {
	return c.ttl > 0 && !now.Before(e.expires)
}

func (c *Cache[K, V]) remove(el *list.Element, r Reason, ev *[]eviction[K, V]) {
	e := el.Value.(*entry[K, V])
	c.ll.Remove(el)
	delete(c.items, e.key)
	*ev = append(*ev, eviction[K, V]{e.key, e.value, r})
}

func (c *Cache[K, V]) purgeExpired(now time.Time, ev *[]eviction[K, V]) {
	for el := c.ll.Back(); el != nil; {
		prev := el.Prev()
		if c.expired(el.Value.(*entry[K, V]), now) {
			c.remove(el, Expired, ev)
		}
		el = prev
	}
}

// unlock releases the lock, then runs callbacks for what the call removed.
func (c *Cache[K, V]) unlock(ev []eviction[K, V]) {
	fn := c.onEvict
	c.mu.Unlock()
	if fn == nil {
		return
	}
	for _, e := range ev {
		fn(e.key, e.value, e.reason)
	}
}

func (c *Cache[K, V]) Put(key K, value V) {
	c.mu.Lock()
	var ev []eviction[K, V]
	now := c.now()
	if el, ok := c.items[key]; ok {
		e := el.Value.(*entry[K, V])
		e.value, e.expires = value, now.Add(c.ttl)
		c.ll.MoveToFront(el)
	} else {
		c.items[key] = c.ll.PushFront(&entry[K, V]{key, value, now.Add(c.ttl)})
	}
	if c.ll.Len() > c.cap {
		c.purgeExpired(now, &ev)
		for c.ll.Len() > c.cap {
			c.remove(c.ll.Back(), Capacity, &ev)
		}
	}
	c.unlock(ev)
}

func (c *Cache[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	var ev []eviction[K, V]
	var zero V
	el, ok := c.items[key]
	if !ok {
		c.unlock(ev)
		return zero, false
	}
	e := el.Value.(*entry[K, V])
	if c.expired(e, c.now()) {
		c.remove(el, Expired, &ev)
		c.unlock(ev)
		return zero, false
	}
	c.ll.MoveToFront(el)
	v := e.value
	c.unlock(ev)
	return v, true
}

func (c *Cache[K, V]) Delete(key K) bool {
	c.mu.Lock()
	var ev []eviction[K, V]
	el, ok := c.items[key]
	if !ok {
		c.unlock(ev)
		return false
	}
	live := !c.expired(el.Value.(*entry[K, V]), c.now())
	r := Deleted
	if !live {
		r = Expired
	}
	c.remove(el, r, &ev)
	c.unlock(ev)
	return live
}

func (c *Cache[K, V]) Len() int {
	c.mu.Lock()
	var ev []eviction[K, V]
	c.purgeExpired(c.now(), &ev)
	n := c.ll.Len()
	c.unlock(ev)
	return n
}

func (c *Cache[K, V]) Keys() []K {
	c.mu.Lock()
	var ev []eviction[K, V]
	c.purgeExpired(c.now(), &ev)
	keys := make([]K, 0, c.ll.Len())
	for el := c.ll.Front(); el != nil; el = el.Next() {
		keys = append(keys, el.Value.(*entry[K, V]).key)
	}
	c.unlock(ev)
	return keys
}
