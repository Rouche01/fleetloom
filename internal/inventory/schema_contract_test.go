package inventory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/model"
)

func TestInventorySchemaContract(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "schemas", "inventory-v1.json"))
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("parse schema: %v", err)
	}

	assertString(t, schema, "$id", "https://fleetloom.theemate.com/schemas/inventory-v1.json")
	required := stringSlice(t, schema["required"])
	assertContainsAll(t, required, "version", "servers")

	defs, _ := schema["$defs"].(map[string]any)
	if defs == nil {
		t.Fatal("missing $defs")
	}
	server, _ := defs["server"].(map[string]any)
	if server == nil {
		t.Fatal("missing $defs.server")
	}
	assertContainsAll(t, stringSlice(t, server["required"]), "id", "ssh")
	serverProps, _ := server["properties"].(map[string]any)
	if serverProps == nil {
		t.Fatal("missing $defs.server.properties")
	}
	if _, ok := serverProps["telemetry"]; !ok {
		t.Fatal("schema missing servers[].telemetry")
	}
	if _, ok := serverProps["expectedUnits"]; !ok {
		t.Fatal("schema missing servers[].expectedUnits")
	}
	eu, _ := defs["expectedUnit"].(map[string]any)
	if eu == nil {
		t.Fatal("missing $defs.expectedUnit")
	}
	assertContainsAll(t, stringSlice(t, eu["required"]), "unit")
	euProps, _ := eu["properties"].(map[string]any)
	if euProps == nil {
		t.Fatal("missing $defs.expectedUnit.properties")
	}
	if _, ok := euProps["unit"]; !ok {
		t.Fatal("schema missing expectedUnit.unit")
	}
	if _, ok := euProps["liveness"]; !ok {
		t.Fatal("schema missing expectedUnit.liveness")
	}
	if _, ok := euProps["diagnose"]; !ok {
		t.Fatal("schema missing expectedUnit.diagnose")
	}
	if _, ok := defs["unitLiveness"]; !ok {
		t.Fatal("missing $defs.unitLiveness")
	}
	if _, ok := defs["unitDiagnose"]; !ok {
		t.Fatal("missing $defs.unitDiagnose")
	}
	telem, _ := defs["telemetry"].(map[string]any)
	if telem == nil {
		t.Fatal("missing $defs.telemetry")
	}
	assertContainsAll(t, stringSlice(t, telem["required"]), "provider")
	telemProps, _ := telem["properties"].(map[string]any)
	provider, _ := telemProps["provider"].(map[string]any)
	if provider == nil {
		t.Fatal("missing $defs.telemetry.properties.provider")
	}
	for name := range KnownTelemetryProviders {
		assertContainsAll(t, stringSlice(t, provider["enum"]), name)
	}

	known, _ := defs["knownTag"].(map[string]any)
	if known == nil {
		t.Fatal("missing $defs.knownTag")
	}
	enum := stringSlice(t, known["enum"])
	for tag := range KnownServerTags {
		assertContainsAll(t, enum, tag)
	}
	if len(enum) != len(KnownServerTags) {
		t.Fatalf("knownTag enum length %d != KnownServerTags %d: %v", len(enum), len(KnownServerTags), enum)
	}

	// Example inventory must remain Parse-valid (Go is authority).
	example, err := os.ReadFile(filepath.Join(root, "servers.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(example); err != nil {
		t.Fatalf("servers.example.json: %v", err)
	}
}

func TestWorkloadRequestSchemaContract(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "schemas", "workload-request-v1.json"))
	if err != nil {
		t.Fatal(err)
	}

	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("parse schema: %v", err)
	}

	assertString(t, schema, "$id", "https://fleetloom.theemate.com/schemas/workload-request-v1.json")
	assertContainsAll(t, stringSlice(t, schema["required"]), "name")

	props, _ := schema["properties"].(map[string]any)
	if props == nil {
		t.Fatal("missing properties")
	}

	rt := reflect.TypeOf(model.WorkloadRequest{})
	for i := 0; i < rt.NumField(); i++ {
		field := rt.Field(i)
		tag := field.Tag.Get("json")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "" {
			continue
		}
		if _, ok := props[name]; !ok {
			t.Fatalf("schema missing WorkloadRequest field %q", name)
		}
	}
	if len(props) != rt.NumField() {
		t.Fatalf("schema property count %d != WorkloadRequest fields %d", len(props), rt.NumField())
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
			t.Fatal("go.mod not found from " + wd)
		}
		dir = parent
	}
}

func assertString(t *testing.T, m map[string]any, key, want string) {
	t.Helper()
	got, _ := m[key].(string)
	if got != want {
		t.Fatalf("%s = %q, want %q", key, got, want)
	}
}

func stringSlice(t *testing.T, v any) []string {
	t.Helper()
	arr, ok := v.([]any)
	if !ok {
		t.Fatalf("expected array, got %T", v)
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("expected string in array, got %T", item)
		}
		out = append(out, s)
	}
	return out
}

func assertContainsAll(t *testing.T, have []string, want ...string) {
	t.Helper()
	set := make(map[string]struct{}, len(have))
	for _, s := range have {
		set[s] = struct{}{}
	}
	for _, w := range want {
		if _, ok := set[w]; !ok {
			t.Fatalf("missing %q in %v", w, have)
		}
	}
}
