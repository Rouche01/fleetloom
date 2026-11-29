package collect

import (
	"sync"
	"time"

	"github.com/richardemate/fleetloom/internal/model"
)

// Cache holds a short-lived fleet snapshot so repeated questions don't re-poll.
type Cache struct {
	mu      sync.Mutex
	ttl     time.Duration
	expires time.Time
	snap    *model.FleetSnapshot
	key     string
}

// NewCache creates a cache with the given TTL. Non-positive TTL disables caching.
func NewCache(ttl time.Duration) *Cache {
	return &Cache{ttl: ttl}
}

// Get returns a cached snapshot when still fresh for the same key.
func (c *Cache) Get(key string) (*model.FleetSnapshot, bool) {
	if c == nil || c.ttl <= 0 {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.snap == nil || c.key != key || time.Now().After(c.expires) {
		return nil, false
	}
	cp := *c.snap
	cp.Hosts = append([]model.HostFacts(nil), c.snap.Hosts...)
	return &cp, true
}

// Put stores a snapshot under key.
func (c *Cache) Put(key string, snap *model.FleetSnapshot) {
	if c == nil || c.ttl <= 0 || snap == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := *snap
	cp.Hosts = append([]model.HostFacts(nil), snap.Hosts...)
	c.snap = &cp
	c.key = key
	c.expires = time.Now().Add(c.ttl)
}

// Clear drops any cached snapshot.
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snap = nil
	c.key = ""
	c.expires = time.Time{}
}
