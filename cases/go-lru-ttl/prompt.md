This folder is the Go module `example.com/lru`. Implement package `lru` in ./lru.go
(relative paths only). Standard library only. Hidden tests compile against exactly this
API, run with `-race`, and use a fake clock:

```go
type Reason int

const (
	Capacity Reason = iota + 1 // evicted to make room
	Expired                    // its TTL passed
	Deleted                    // removed by Delete
)

type Cache[K comparable, V any] struct{ /* yours */ }

// New makes a cache holding at most capacity live entries. ttl <= 0 means entries never
// expire. now is the clock; nil means time.Now. New panics if capacity < 1.
func New[K comparable, V any](capacity int, ttl time.Duration, now func() time.Time) *Cache[K, V]

// OnEvict sets a callback run for every entry that leaves the cache, with the reason.
// Replacing a key's value with Put is not an eviction.
func (c *Cache[K, V]) OnEvict(fn func(key K, value V, reason Reason))

func (c *Cache[K, V]) Put(key K, value V)
func (c *Cache[K, V]) Get(key K) (V, bool)
func (c *Cache[K, V]) Delete(key K) bool
func (c *Cache[K, V]) Len() int
func (c *Cache[K, V]) Keys() []K
```

Rules:

1. An entry stored at time T expires at T+ttl: it is expired when now >= T+ttl.
2. `Put` stores or replaces the value, restarts the entry's TTL, and makes it most recently
   used. If that leaves more than `capacity` entries, first remove every expired entry
   (reason `Expired`), then, while still over capacity, remove the least recently used
   (reason `Capacity`).
3. `Get` of a live entry returns it and makes it most recently used. `Get` of an expired
   entry removes it (reason `Expired`) and reports a miss.
4. `Delete` of a live entry removes it (reason `Deleted`) and returns true. `Delete` of an
   expired entry removes it with reason `Expired` and returns false. Unknown key: false.
5. `Len` and `Keys` first remove every expired entry (reason `Expired`). `Keys` returns
   the live keys from most to least recently used. `Len` and `Keys` do not change recency.
6. When several entries are removed in one call, callbacks run from least to most
   recently used.
7. All methods are safe for concurrent use. Callbacks run after the cache's lock is
   released, so a callback may itself call any method of the same cache without
   deadlocking. Callbacks for one call run before that call returns.

Write your own tests and run `go vet ./... && go test -race ./...` before finishing.
