package collect_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestPersistentCacheCrossInstance(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ttl := time.Minute
	key := "sovg-1@sovg-1"
	snap := &model.FleetSnapshot{
		CollectedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		Hosts: []model.HostFacts{
			{ServerID: "sovg-1", Name: "Sovg-1", Reachable: true},
		},
	}

	writer := collect.NewCache(ttl)
	writer.Dir = dir
	writer.Put(key, snap)

	reader := collect.NewCache(ttl)
	reader.Dir = dir
	got, ok := reader.Get(key)
	if !ok {
		t.Fatal("expected disk cache hit in second process/instance")
	}
	if len(got.Hosts) != 1 || got.Hosts[0].ServerID != "sovg-1" {
		t.Fatalf("unexpected snapshot: %#v", got)
	}

	// Ensure a real file was written under the cache dir.
	matches, err := filepath.Glob(filepath.Join(dir, "snapshot-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("cache files = %v, want 1", matches)
	}
}

func TestPersistentCacheExpiry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	key := "lab@lab"
	snap := &model.FleetSnapshot{
		Hosts: []model.HostFacts{{ServerID: "lab", Reachable: true}},
	}

	c := collect.NewCache(10 * time.Millisecond)
	c.Dir = dir
	c.Put(key, snap)
	time.Sleep(25 * time.Millisecond)

	fresh := collect.NewCache(10 * time.Millisecond)
	fresh.Dir = dir
	if _, ok := fresh.Get(key); ok {
		t.Fatal("expected expired disk entry to miss")
	}
}
