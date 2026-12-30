package correction

import (
	"crypto/sha256"
	"encoding/hex"
	"sync/atomic"

	lru "github.com/hashicorp/golang-lru/v2"
)

// sentenceCache stores candidate sets with spans relative to the sentence.
// Finalization gives IDs for each request. The key includes the model, full
// system prompt with personalization, sentence text, neighbor context, picky mode, and advisory mode.
// An entry with no candidates counts as a hit. The cache can keep fast-path
// candidates until finalization. Finalization can remove all of them.
type sentenceCache struct {
	lru *lru.Cache[string, correctionCandidates]
	// hits/misses are atomic counters surfaced via Stats() for the /stats
	// cache_metrics block (see CacheMetrics in service.go). Plain uint64
	// fields incremented with sync/atomic rather than a mutex: get() is on
	// the hot request path and a counter bump must not add lock contention
	// on top of the LRU's own internal locking.
	hits, misses uint64
}

// newSentenceCache builds a cache with the given entry capacity. size <= 0
// returns nil (callers treat a nil cache as disabled).
func newSentenceCache(size int) *sentenceCache {
	if size <= 0 {
		return nil
	}
	c, err := lru.New[string, correctionCandidates](size)
	if err != nil {
		return nil
	}
	return &sentenceCache{lru: c}
}

// sentenceCacheKey hashes the inputs. The \x00 separators distinguish adjacent
// inputs ("ab"+"c" and "a"+"bc").
//
// The system prompt uses the same instruction for all non-empty context.
// Hash the full context so requests with different neighbor text use different keys.
//
// The last slot records advisory mode. There is a \x00 between the mode slots.
// Requests with different advisory settings do not share a cache entry or a singleflight result.
// The cache and singleflight group are in memory. Migration is not necessary.
func sentenceCacheKey(baseModel, system, sentence, context string, picky, advisory bool) string {
	h := sha256.New()
	h.Write([]byte(baseModel))
	h.Write([]byte{0})
	h.Write([]byte(system))
	h.Write([]byte{0})
	h.Write([]byte(sentence))
	h.Write([]byte{0})
	h.Write([]byte(context))
	h.Write([]byte{0})
	if picky {
		h.Write([]byte{1})
	}
	h.Write([]byte{0})
	if advisory {
		h.Write([]byte{1})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) sentenceRequestKey(req Request) string {
	key := sentenceCacheKey(s.baseModel, s.pb.Build(req).System, req.Text, req.Context, req.Picky, req.Advisory)
	if s.usesGECToRChatLimits(req.Source) || ((len(s.chatDisabledRules) > 0 || s.skipChatCapitals) && isChatSource(req.Source)) {
		key += ":chat"
	}
	return key
}

func (c *sentenceCache) get(key string) (correctionCandidates, bool) {
	if c == nil {
		return correctionCandidates{}, false
	}
	v, ok := c.lru.Get(key)
	if !ok {
		atomic.AddUint64(&c.misses, 1)
		return correctionCandidates{}, false
	}
	atomic.AddUint64(&c.hits, 1)
	return v.clone(), true
}

func (c *sentenceCache) add(key string, candidates correctionCandidates) {
	if c == nil {
		return
	}
	c.lru.Add(key, candidates.clone())
}

// stats reports the cumulative hit/miss counts (nil-safe: a disabled cache
// reports zero for both).
func (c *sentenceCache) stats() (hits, misses uint64) {
	if c == nil {
		return 0, 0
	}
	return atomic.LoadUint64(&c.hits), atomic.LoadUint64(&c.misses)
}
