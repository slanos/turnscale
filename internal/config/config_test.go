package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	yaml := `
hostname: "mcp"
state_dir: "/tmp/mcp-gw-test"
servers:
  gitea:
    url: "http://localhost:8091/mcp"
    transport: "streamable-http"
  nomad:
    url: "http://localhost:8090/mcp"
policies:
  - name: "admin"
    match:
      identity: ["scott@github"]
    allow: ["*"]
  - name: "agents"
    match:
      tags: ["tag:ai-agent"]
    allow: ["gitea", "nomad"]
    deny_tools: ["mcp__gitea__delete_*"]
  - name: "deny-all"
    match:
      identity: ["*"]
    deny: ["*"]
`
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.Hostname != "mcp" {
		t.Errorf("hostname = %q, want %q", cfg.Hostname, "mcp")
	}
	if cfg.StateDir != "/tmp/mcp-gw-test" {
		t.Errorf("state_dir = %q, want %q", cfg.StateDir, "/tmp/mcp-gw-test")
	}
	if len(cfg.Servers) != 2 {
		t.Fatalf("servers count = %d, want 2", len(cfg.Servers))
	}
	if cfg.Servers["gitea"].URL != "http://localhost:8091/mcp" {
		t.Errorf("gitea url = %q", cfg.Servers["gitea"].URL)
	}
	// nomad should get default transport
	if cfg.Servers["nomad"].Transport != "streamable-http" {
		t.Errorf("nomad transport = %q, want streamable-http", cfg.Servers["nomad"].Transport)
	}
	if len(cfg.Policies) != 3 {
		t.Fatalf("policies count = %d, want 3", len(cfg.Policies))
	}
	if cfg.Policies[1].DenyTools[0] != "mcp__gitea__delete_*" {
		t.Errorf("deny_tools[0] = %q", cfg.Policies[1].DenyTools[0])
	}
}

func TestLoadMissingHostname(t *testing.T) {
	yaml := `
servers:
  test:
    url: "http://localhost:8080"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for missing hostname")
	}
}

func TestLoadNoServers(t *testing.T) {
	yaml := `
hostname: "mcp"
servers: {}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected error for no servers")
	}
}

func TestExpandTilde(t *testing.T) {
	yaml := `
hostname: "mcp"
state_dir: "~/test-state"
servers:
  test:
    url: "http://localhost:8080"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	home, _ := os.UserHomeDir()
	want := filepath.Join(home, "test-state")
	if cfg.StateDir != want {
		t.Errorf("state_dir = %q, want %q", cfg.StateDir, want)
	}
}

func TestSave(t *testing.T) {
	yaml := `
hostname: "mcp"
state_dir: "/tmp/test"
servers:
  gitea:
    url: "http://localhost:8091/mcp"
    transport: "streamable-http"
policies:
  - name: "deny"
    match:
      identity: ["*"]
    deny: ["*"]
`
	dir := t.TempDir()
	path := filepath.Join(dir, "gateway.yaml")
	os.WriteFile(path, []byte(yaml), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	// Modify and save
	cfg.Servers["nomad"] = Server{URL: "http://localhost:8090/mcp", Transport: "streamable-http"}
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Reload and verify
	cfg2, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(cfg2.Servers) != 2 {
		t.Errorf("expected 2 servers after save, got %d", len(cfg2.Servers))
	}
	if cfg2.Servers["nomad"].URL != "http://localhost:8090/mcp" {
		t.Errorf("nomad url = %q", cfg2.Servers["nomad"].URL)
	}
}

func TestSaveNoPath(t *testing.T) {
	cfg := &Config{Hostname: "test", Servers: map[string]Server{"x": {URL: "http://x"}}}
	if err := cfg.Save(); err == nil {
		t.Error("expected error when saving with no path")
	}
}

func TestPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.yaml")
	os.WriteFile(path, []byte("hostname: test\nservers:\n  x:\n    url: http://x\n"), 0644)

	cfg, _ := Load(path)
	if cfg.Path() != path {
		t.Errorf("Path() = %q, want %q", cfg.Path(), path)
	}
}
