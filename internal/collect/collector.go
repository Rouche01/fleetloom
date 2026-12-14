package collect

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// Collector polls enabled servers in parallel over SSH.
type Collector struct {
	Runner  Runner
	Cache   *Cache
	Timeout time.Duration
	Now     func() time.Time
}

// New creates a collector that uses the system ssh binary and a 30s disk-backed cache.
func New() *Collector {
	return NewWithTTL(defaultCacheTTL)
}

// NewWithTTL creates a collector with the given snapshot cache TTL.
// Non-positive TTL disables caching.
func NewWithTTL(ttl time.Duration) *Collector {
	return &Collector{
		Runner:  &SystemSSH{Timeout: 20 * time.Second},
		Cache:   NewPersistentCache(ttl),
		Timeout: 20 * time.Second,
		Now:     time.Now,
	}
}

// CollectFleet polls every provided server (caller should pass enabled hosts).
// Per-host SSH failures become unreachable HostFacts with errors; they do not
// fail the whole fleet poll.
func (c *Collector) CollectFleet(ctx context.Context, servers []inventory.ResolvedServer) *model.FleetSnapshot {
	now := c.now()
	key := cacheKey(servers)
	if cached, ok := c.Cache.Get(key); ok {
		return cached
	}

	type result struct {
		facts model.HostFacts
	}

	results := make([]result, len(servers))
	var wg sync.WaitGroup
	for i, server := range servers {
		wg.Add(1)
		go func(i int, server inventory.ResolvedServer) {
			defer wg.Done()
			results[i] = result{facts: c.collectOne(ctx, server, now)}
		}(i, server)
	}
	wg.Wait()

	hosts := make([]model.HostFacts, 0, len(results))
	for _, r := range results {
		hosts = append(hosts, r.facts)
	}
	sort.Slice(hosts, func(i, j int) bool {
		return hosts[i].ServerID < hosts[j].ServerID
	})

	snap := &model.FleetSnapshot{
		CollectedAt: now,
		Hosts:       hosts,
	}
	c.Cache.Put(key, snap)
	return snap
}

func (c *Collector) collectOne(ctx context.Context, server inventory.ResolvedServer, now time.Time) model.HostFacts {
	runner := c.Runner
	if runner == nil {
		runner = &SystemSSH{Timeout: c.Timeout}
	}

	out, err := runner.Run(ctx, server.SSH, BuildRemoteScript(server.ExpectedUnits))
	if err != nil {
		expectedUnits := make([]string, 0, len(server.ExpectedUnits))
		for _, u := range server.ExpectedUnits {
			if name := strings.TrimSpace(u.Unit); name != "" {
				expectedUnits = append(expectedUnits, name)
			}
		}
		facts := model.HostFacts{
			ServerID:         server.ID,
			Name:             server.Name,
			Tags:             append([]string(nil), server.Tags...),
			ExpectedServices: append([]string(nil), server.ExpectedServices...),
			ExpectedUnits:    expectedUnits,
			UnitStatuses:      []model.UnitStatusFacts{},
			StorageMount:     strings.TrimSpace(server.StorageMount),
			Reachable:        false,
			CollectedAt:      now,
			Containers:       []model.ContainerFacts{},
		}
		issueSSHUnreachable(&facts, err.Error())
		return facts
	}
	return ParseRemoteOutput(server, out, now)
}

func (c *Collector) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func cacheKey(servers []inventory.ResolvedServer) string {
	parts := make([]string, 0, len(servers))
	for _, s := range servers {
		parts = append(parts, fmt.Sprintf("%s@%s", s.ID, s.SSH.Host))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}
