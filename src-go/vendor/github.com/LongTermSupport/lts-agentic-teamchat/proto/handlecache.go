package proto

import (
	"strings"
	"sync"
)

// handleCacheMax bounds the handle cache: a string comes from outside (a user id on the wire), so
// the cache never holds more than this many, and when it is full it is emptied, never grown.
const handleCacheMax = 4096

// handleAnswer is what the pattern said about one string.
type handleAnswer struct {
	handle Handle
	ok     bool
}

// handleCache keeps the pattern's answers for the strings the engine and the store ask about again
// and again (a team's few user ids, read on every event and every store check). It holds only a
// string no longer than a user id, so a long hostile string is matched but never kept.
var handleCache = struct {
	mu sync.RWMutex
	m  map[string]handleAnswer
}{m: make(map[string]handleAnswer)}

// parseHandleUncached is the pattern's own answer, the cache's source of truth.
func parseHandleUncached(s string) (Handle, bool) {
	m := handleRe.FindStringSubmatch(s)
	if m == nil {
		return Handle{}, false
	}
	return Handle{Repo: m[1], Seat: m[2], Site: m[3], Type: m[4]}, true
}

// parseHandleCached answers from the cache, or from the pattern and then keeps the answer.
func parseHandleCached(s string) (Handle, bool) {
	if len(s) > maxUserID {
		return parseHandleUncached(s)
	}
	handleCache.mu.RLock()
	a, found := handleCache.m[s]
	handleCache.mu.RUnlock()
	if found {
		return a.handle, a.ok
	}
	h, ok := parseHandleUncached(s)
	if !ok {
		return h, ok
	}
	// The key and the handle's fields are copies: a string cut out of a larger one would keep the
	// whole larger one alive for as long as the cache holds it.
	h = Handle{Repo: strings.Clone(h.Repo), Seat: strings.Clone(h.Seat), Site: strings.Clone(h.Site), Type: strings.Clone(h.Type)}
	handleCache.mu.Lock()
	if len(handleCache.m) >= handleCacheMax {
		clear(handleCache.m)
	}
	handleCache.m[strings.Clone(s)] = handleAnswer{handle: h, ok: true}
	handleCache.mu.Unlock()
	return h, true
}

// handleCacheLen is how many strings the cache holds (for the tests).
func handleCacheLen() int {
	handleCache.mu.RLock()
	defer handleCache.mu.RUnlock()
	return len(handleCache.m)
}

// resetHandleCache empties the cache (for the tests).
func resetHandleCache() {
	handleCache.mu.Lock()
	clear(handleCache.m)
	handleCache.mu.Unlock()
}
