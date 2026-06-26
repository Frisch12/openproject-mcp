package openproject

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ── DefaultConfigPath ──

func TestDefaultConfigPath_ReturnsDefaultWhenEnvNotSet(t *testing.T) {
	t.Setenv("OPENPROJECT_MCP_CONFIG", "")

	path := DefaultConfigPath()

	if path == "" {
		t.Error("expected non-empty path")
	}
	if !strings.Contains(path, "openproject-mcp") {
		t.Errorf("expected path to contain 'openproject-mcp', got %q", path)
	}
	if !strings.HasSuffix(path, "config.json") {
		t.Errorf("expected path to end with 'config.json', got %q", path)
	}
}

func TestDefaultConfigPath_ReturnsEnvVarWhenSet(t *testing.T) {
	expected := "/custom/path/to/config.json"
	t.Setenv("OPENPROJECT_MCP_CONFIG", expected)

	path := DefaultConfigPath()

	if path != expected {
		t.Errorf("expected %q, got %q", expected, path)
	}
}

// ── LoadConfig ──

func TestLoadConfig_ReturnsEmptyConfigForNonExistentFile(t *testing.T) {
	dir := t.TempDir()
	nonExistentPath := filepath.Join(dir, "does-not-exist.json")

	cfg, err := LoadConfig(nonExistentPath)

	if err != nil {
		t.Fatalf("expected no error for non-existent file, got: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	if cfg.DefaultInstance != "" {
		t.Errorf("expected empty DefaultInstance, got %q", cfg.DefaultInstance)
	}
	if cfg.Instances == nil {
		t.Error("expected Instances map to be initialized (non-nil)")
	}
}

func TestLoadConfig_LoadsValidJsonFile(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	data := `{
		"default_instance": "home",
		"instances": {
			"home": {
				"host": "https://op.example.com",
				"apikey": "secret-token",
				"insecure": false
			}
		}
	}`
	if err := os.WriteFile(configPath, []byte(data), 0600); err != nil {
		t.Fatalf("failed to write test config: %v", err)
	}

	cfg, err := LoadConfig(configPath)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DefaultInstance != "home" {
		t.Errorf("expected DefaultInstance 'home', got %q", cfg.DefaultInstance)
	}
	inst, ok := cfg.Instances["home"]
	if !ok {
		t.Fatal("expected 'home' instance to exist")
	}
	if inst.Host != "https://op.example.com" {
		t.Errorf("expected host 'https://op.example.com', got %q", inst.Host)
	}
	if inst.APIKey != "secret-token" {
		t.Errorf("expected apikey 'secret-token', got %q", inst.APIKey)
	}
}

func TestLoadConfig_ReturnsErrorForInvalidJson(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{not valid json`), 0600); err != nil {
		t.Fatalf("failed to write test config: %v", err)
	}

	cfg, err := LoadConfig(configPath)

	if err == nil {
		t.Error("expected error for invalid JSON, got nil")
	}
	if cfg != nil {
		t.Error("expected nil config on error")
	}
}

// ── SaveConfig ──

func TestSaveConfig_RoundtripPreservesAllFields(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "sub", "config.json")
	original := &Config{
		DefaultInstance: "work",
		Instances: map[string]InstanceConfig{
			"work": {Host: "https://op.work.example.com", APIKey: "tok-work", Insecure: false},
			"dev":  {Host: "http://localhost:8080", APIKey: "tok-dev", Insecure: true},
		},
	}

	if err := SaveConfig(configPath, original); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	loaded, err := LoadConfig(configPath)

	if err != nil {
		t.Fatalf("LoadConfig after save failed: %v", err)
	}
	if loaded.DefaultInstance != "work" {
		t.Errorf("expected DefaultInstance 'work', got %q", loaded.DefaultInstance)
	}
	if len(loaded.Instances) != 2 {
		t.Fatalf("expected 2 instances, got %d", len(loaded.Instances))
	}
	if loaded.Instances["work"].APIKey != "tok-work" {
		t.Errorf("expected work apikey, got %q", loaded.Instances["work"].APIKey)
	}
	if !loaded.Instances["dev"].Insecure {
		t.Error("expected dev instance to have Insecure=true")
	}
}

func TestSaveConfig_CreatesIntermediateDirectories(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "a", "b", "c", "config.json")
	cfg := &Config{Instances: make(map[string]InstanceConfig)}

	if err := SaveConfig(configPath, cfg); err != nil {
		t.Fatalf("expected no error when creating intermediate dirs, got: %v", err)
	}
	if _, statErr := os.Stat(configPath); statErr != nil {
		t.Errorf("expected file to exist at %s: %v", configPath, statErr)
	}
}

func TestSaveConfig_UsesRestrictivePermissions(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	cfg := &Config{Instances: map[string]InstanceConfig{"x": {Host: "h", APIKey: "k"}}}

	if err := SaveConfig(configPath, cfg); err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}
	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("expected file mode 0600, got %o", perm)
	}
}

// ── Config mutations ──

func TestAddInstance_FirstInstanceBecomesDefault(t *testing.T) {
	cfg := &Config{Instances: make(map[string]InstanceConfig)}
	cfg.AddInstance("first", InstanceConfig{Host: "https://first.example.com", APIKey: "k"})

	if cfg.DefaultInstance != "first" {
		t.Errorf("expected DefaultInstance 'first', got %q", cfg.DefaultInstance)
	}
}

func TestAddInstance_SubsequentInstanceDoesNotOverrideDefault(t *testing.T) {
	cfg := &Config{Instances: make(map[string]InstanceConfig)}
	cfg.AddInstance("first", InstanceConfig{Host: "https://first.example.com", APIKey: "k1"})
	cfg.AddInstance("second", InstanceConfig{Host: "https://second.example.com", APIKey: "k2"})

	if cfg.DefaultInstance != "first" {
		t.Errorf("expected DefaultInstance to remain 'first', got %q", cfg.DefaultInstance)
	}
}

func TestRemoveInstance_ReassignsDefaultToRemainingInstance(t *testing.T) {
	cfg := &Config{DefaultInstance: "a", Instances: make(map[string]InstanceConfig)}
	cfg.Instances["a"] = InstanceConfig{Host: "https://a.example.com", APIKey: "ka"}
	cfg.Instances["b"] = InstanceConfig{Host: "https://b.example.com", APIKey: "kb"}

	if err := cfg.RemoveInstance("a"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DefaultInstance != "b" {
		t.Errorf("expected DefaultInstance reassigned to 'b', got %q", cfg.DefaultInstance)
	}
}

func TestRemoveInstance_ReturnsErrorForNonExistentInstance(t *testing.T) {
	cfg := &Config{Instances: make(map[string]InstanceConfig)}
	if err := cfg.RemoveInstance("ghost"); err == nil {
		t.Error("expected error when removing non-existent instance")
	}
}

func TestSetDefault_ReturnsErrorForNonExistentInstance(t *testing.T) {
	cfg := &Config{Instances: make(map[string]InstanceConfig)}
	cfg.AddInstance("existing", InstanceConfig{Host: "https://example.com", APIKey: "k"})

	if err := cfg.SetDefault("nonexistent"); err == nil {
		t.Error("expected error when setting default to non-existent instance")
	}
	if cfg.DefaultInstance != "existing" {
		t.Errorf("expected DefaultInstance to remain 'existing', got %q", cfg.DefaultInstance)
	}
}

// ── Registry ──

func TestRegistry_GetClient_UnknownInstanceReturnsError(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{Instances: make(map[string]InstanceConfig)}
	cfg.AddInstance("home", InstanceConfig{Host: "https://op.example.com", APIKey: "k"})
	reg := NewRegistry(filepath.Join(dir, "config.json"), cfg)

	if _, err := reg.GetClient("ghost"); err == nil {
		t.Error("expected error for unknown instance")
	}
}

func TestRegistry_GetClient_EmptyResolvesToDefault(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{Instances: make(map[string]InstanceConfig)}
	cfg.AddInstance("home", InstanceConfig{Host: "https://op.example.com", APIKey: "k"})
	reg := NewRegistry(filepath.Join(dir, "config.json"), cfg)

	client, err := reg.GetClient("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client.BaseURL() != "https://op.example.com" {
		t.Errorf("expected default client base URL, got %q", client.BaseURL())
	}
}

// ── EncodeFilters / CollectionQuery ──

func TestEncodeFilters_BuildsJsonArray(t *testing.T) {
	out, err := EncodeFilters([]Filter{
		{Name: "status", Operator: "=", Values: []string{"1", "2"}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var arr []map[string]map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if len(arr) != 1 {
		t.Fatalf("expected 1 filter, got %d", len(arr))
	}
	if arr[0]["status"]["operator"] != "=" {
		t.Errorf("expected operator '=', got %v", arr[0]["status"]["operator"])
	}
}

func TestEncodeFilters_EmptyReturnsEmptyString(t *testing.T) {
	out, err := EncodeFilters(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "" {
		t.Errorf("expected empty string, got %q", out)
	}
}

func TestCollectionQuery_IncludesFiltersAndPagination(t *testing.T) {
	q, err := CollectionQuery(
		[]Filter{{Name: "project", Operator: "=", Values: []string{"3"}}},
		map[string]string{"pageSize": "20", "offset": "1", "empty": ""},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(q, "?") {
		t.Errorf("expected query to start with '?', got %q", q)
	}
	if !strings.Contains(q, "pageSize=20") {
		t.Errorf("expected pageSize in query, got %q", q)
	}
	if !strings.Contains(q, "filters=") {
		t.Errorf("expected filters in query, got %q", q)
	}
	if strings.Contains(q, "empty=") {
		t.Errorf("expected empty param to be skipped, got %q", q)
	}
}

func TestUnwrapCollection_ParsesElementsAndTotal(t *testing.T) {
	data := []byte(`{"total":2,"count":2,"_embedded":{"elements":[{"id":1},{"id":2}]}}`)
	elements, total, err := UnwrapCollection(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Errorf("expected total 2, got %d", total)
	}
	if len(elements) != 2 {
		t.Errorf("expected 2 elements, got %d", len(elements))
	}
}
