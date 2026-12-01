package collect

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Rouche01/fleetloom/internal/model"
)

const defaultCacheTTL = 30 * time.Second

// diskEntry is the on-disk snapshot envelope.
type diskEntry struct {
	Key       string               `json:"key"`
	ExpiresAt time.Time            `json:"expiresAt"`
	Snapshot  *model.FleetSnapshot `json:"snapshot"`
}

// Cache holds a short-lived fleet snapshot so repeated questions don't re-poll.
// When Dir is set, entries are also written under that directory so consecutive
// CLI/MCP processes can reuse a fresh snapshot.
type Cache struct {
	mu      sync.Mutex
	ttl     time.Duration
	expires time.Time
	snap    *model.FleetSnapshot
	key     string
	Dir     string
}

// DefaultCacheTTL is the process/disk cache lifetime used by collect.New.
func DefaultCacheTTL() time.Duration {
	return defaultCacheTTL
}

// DefaultCacheDir returns ~/.cache/fleetloom.
func DefaultCacheDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "fleetloom"), nil
}

// NewCache creates an in-memory-only cache with the given TTL.
// Non-positive TTL disables caching.
func NewCache(ttl time.Duration) *Cache {
	return &Cache{ttl: ttl}
}

// NewPersistentCache creates a cache that mirrors entries to ~/.cache/fleetloom.
// Non-positive TTL disables caching (memory and disk).
func NewPersistentCache(ttl time.Duration) *Cache {
	c := &Cache{ttl: ttl}
	if dir, err := DefaultCacheDir(); err == nil {
		c.Dir = dir
	}
	return c
}

// Get returns a cached snapshot when still fresh for the same key.
func (c *Cache) Get(key string) (*model.FleetSnapshot, bool) {
	if c == nil || c.ttl <= 0 {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.snap != nil && c.key == key && time.Now().Before(c.expires) {
		return cloneSnapshot(c.snap), true
	}
	if snap, ok := c.readDiskLocked(key); ok {
		c.snap = snap
		c.key = key
		// c.expires already set from disk entry inside readDiskLocked.
		return cloneSnapshot(snap), true
	}
	return nil, false
}

// Put stores a snapshot under key (memory and optional disk).
func (c *Cache) Put(key string, snap *model.FleetSnapshot) {
	if c == nil || c.ttl <= 0 || snap == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := cloneSnapshot(snap)
	c.snap = cp
	c.key = key
	c.expires = time.Now().Add(c.ttl)
	c.writeDiskLocked(key, cp, c.expires)
}

// Clear drops any cached snapshot from memory and disk for the active key.
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key != "" {
		_ = os.Remove(c.diskPath(c.key))
	}
	c.snap = nil
	c.key = ""
	c.expires = time.Time{}
}

func (c *Cache) diskPath(key string) string {
	sum := sha256.Sum256([]byte(key))
	name := "snapshot-" + hex.EncodeToString(sum[:8]) + ".json"
	return filepath.Join(c.Dir, name)
}

func (c *Cache) readDiskLocked(key string) (*model.FleetSnapshot, bool) {
	if c.Dir == "" {
		return nil, false
	}
	path := c.diskPath(key)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var entry diskEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		_ = os.Remove(path)
		return nil, false
	}
	if entry.Key != key || entry.Snapshot == nil || time.Now().After(entry.ExpiresAt) {
		if time.Now().After(entry.ExpiresAt) {
			_ = os.Remove(path)
		}
		return nil, false
	}
	c.expires = entry.ExpiresAt
	return cloneSnapshot(entry.Snapshot), true
}

func (c *Cache) writeDiskLocked(key string, snap *model.FleetSnapshot, expires time.Time) {
	if c.Dir == "" {
		return
	}
	if err := os.MkdirAll(c.Dir, 0o755); err != nil {
		return
	}
	entry := diskEntry{
		Key:       key,
		ExpiresAt: expires,
		Snapshot:  snap,
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	path := c.diskPath(key)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func cloneSnapshot(snap *model.FleetSnapshot) *model.FleetSnapshot {
	if snap == nil {
		return nil
	}
	cp := *snap
	cp.Hosts = append([]model.HostFacts(nil), snap.Hosts...)
	if len(snap.Drift) > 0 {
		cp.Drift = append([]model.DriftFinding(nil), snap.Drift...)
	}
	return &cp
}
