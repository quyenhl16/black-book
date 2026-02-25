package spgw

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"sync"
	"time"
)

type TAI struct {
	MCC string
	MNC string
	TAC uint32
}

func (t TAI) String() string {
	// compact and stable key
	return t.MCC + "-" + t.MNC + "-" + itoaU32(t.TAC)
}

func itoaU32(v uint32) string {
	// tiny itoa to avoid fmt in hot path
	if v == 0 {
		return "0"
	}
	buf := [10]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

type PairKey struct {
	TAI string
	APN string
}

type PairSetEntry struct {
	Pairs     []Pair
	ExpiresAt time.Time
	NrAction  NrActionForGwSelection
	Rule      string
}

type PairSetCache struct {
	mu   sync.RWMutex
	ttl  time.Duration
	data map[string]PairSetEntry
}

func NewPairSetCache(ttl time.Duration) *PairSetCache {
	return &PairSetCache{
		ttl:  ttl,
		data: make(map[string]PairSetEntry),
	}
}

func cacheKey(tai TAI, apn string) string {
	return tai.String() + "|" + apn
}

func (c *PairSetCache) Get(tai TAI, apn string, nr NrActionForGwSelection, rule string) ([]Pair, bool) {
	key := cacheKey(tai, apn)

	c.mu.RLock()
	ent, ok := c.data[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}

	if ent.NrAction != nr || ent.Rule != rule {
		return nil, false
	}

	if time.Now().After(ent.ExpiresAt) {
		c.mu.Lock()
		delete(c.data, key)
		c.mu.Unlock()
		return nil, false
	}

	return ent.Pairs, true
}

func (c *PairSetCache) Put(tai TAI, apn string, nr NrActionForGwSelection, rule string, pairs []Pair) {
	key := cacheKey(tai, apn)

	c.mu.Lock()
	c.data[key] = PairSetEntry{
		Pairs:     pairs,
		ExpiresAt: time.Now().Add(c.ttl),
		NrAction:  nr,
		Rule:      rule,
	}
	c.mu.Unlock()
}

func (c *PairSetCache) Invalidate(tai TAI, apn string) {
	key := cacheKey(tai, apn)
	c.mu.Lock()
	delete(c.data, key)
	c.mu.Unlock()
}

// PickPairForUE selects 1 pair deterministically per IMSI with weighted distribution.
// Higher weight => higher selection probability.
func PickPairForUE(imsi string, pairs []Pair) Pair {
	if len(pairs) == 0 {
		return Pair{}
	}
	if len(pairs) == 1 {
		return pairs[0]
	}

	bestIdx := 0
	bestScore := -1.0

	for i := range pairs {
		w := weightFromPreference(pairs[i])     // > 0
		u := hashToUnitInterval(imsi, pairs[i]) // (0,1)

		// Efraimidis–Spirakis: score = u^(1/w), pick max
		score := math.Pow(u, 1.0/w)

		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	return pairs[bestIdx]
}

// weightFromPreference: preference lower => higher weight.
// Use PGW preference as main knob (recommended).
func weightFromPreference(p Pair) float64 {
	pref := p.PGW.Preference
	if pref < 0 {
		pref = 0
	}
	// pref=0 => 1.0, pref=3 => 0.25 ...
	return 1.0 / float64(pref+1)
}

// hashToUnitInterval returns u in (0,1), deterministic per (key, pair).
func hashToUnitInterval(key string, p Pair) float64 {
	s := key + "|" + p.SGW.ID + "|" + p.PGW.ID
	h := sha256.Sum256([]byte(s))
	v := binary.BigEndian.Uint64(h[:8])

	// u in (0,1): (v+1)/(MaxUint64+2) avoids 0 and 1
	// Use float64 denom safely (no uint64 overflow).
	denom := float64(math.MaxUint64) + 2.0
	u := float64(v+1) / denom

	// paranoia guard
	if u <= 0 {
		u = math.SmallestNonzeroFloat64
	}
	if u >= 1 {
		u = 1 - 1e-16
	}
	return u
}

// Note:
//Top N: 3–6
//Khi gateway down → invalidate những cache entry chứa gateway đó
//Khi DNS update → clear toàn cache
