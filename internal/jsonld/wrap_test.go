package jsonld_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rouche01/fleetloom/internal/jsonld"
	"github.com/Rouche01/fleetloom/internal/model"
)

func TestContextDocumentShape(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "schemas", "fleetloom-context.jsonld"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse context: %v", err)
	}
	ctx, ok := doc["@context"].(map[string]any)
	if !ok {
		t.Fatal("missing @context object")
	}
	for _, key := range []string{
		"@vocab", "Host", "Workload", "serverId", "tags", "expectedServices",
		"collectionIssues", "teachNotes", "hosts", "snapshot",
	} {
		if _, ok := ctx[key]; !ok {
			t.Fatalf("context missing term %q", key)
		}
	}
	if id, _ := doc["@id"].(string); id != jsonld.ContextURL {
		t.Fatalf("@id = %q, want %q", id, jsonld.ContextURL)
	}

	mcpCopy, err := os.ReadFile(filepath.Join(root, "adapters", "mcp-ts", "assets", "fleetloom-context.jsonld"))
	if err != nil {
		t.Fatal(err)
	}
	if string(mcpCopy) != string(raw) {
		t.Fatal("adapters/mcp-ts/assets/fleetloom-context.jsonld must match schemas/fleetloom-context.jsonld")
	}
}

func TestWrapObjectPreservesFields(t *testing.T) {
	in := model.FleetStatus{
		Summary: "ok",
		Snapshot: model.FleetSnapshot{
			Hosts: []model.HostFacts{{ServerID: "sovg-1", Name: "Sovg-1", Reachable: true}},
		},
	}
	wrapped, err := jsonld.WrapObject(in)
	if err != nil {
		t.Fatal(err)
	}
	if wrapped["@context"] != jsonld.ContextURL {
		t.Fatalf("@context = %#v", wrapped["@context"])
	}
	if wrapped["summary"] != "ok" {
		t.Fatalf("summary lost: %#v", wrapped["summary"])
	}
	snap, ok := wrapped["snapshot"].(map[string]any)
	if !ok {
		t.Fatalf("snapshot type %T", wrapped["snapshot"])
	}
	hosts, ok := snap["hosts"].([]any)
	if !ok || len(hosts) != 1 {
		t.Fatalf("hosts = %#v", snap["hosts"])
	}
	host, _ := hosts[0].(map[string]any)
	if host["serverId"] != "sovg-1" {
		t.Fatalf("serverId renamed or lost: %#v", host)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
