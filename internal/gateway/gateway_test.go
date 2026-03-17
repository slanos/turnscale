package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/slanos/turnscale/internal/audit"
	"github.com/slanos/turnscale/internal/config"
	"github.com/slanos/turnscale/internal/identity"
	"github.com/slanos/turnscale/internal/policy"
	"tailscale.com/tailcfg"
)

// mockIdentifier returns a fixed caller for all requests.
type mockIdentifier struct {
	caller *identity.Caller
	err    error
}

func (m *mockIdentifier) Identify(r *http.Request) (*identity.Caller, error) {
	return m.caller, m.err
}

// fakeMCPBackend returns a test server that echoes JSON-RPC requests.
func fakeMCPBackend() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Method string `json:"method"`
			ID     any    `json:"id"`
		}
		json.Unmarshal(body, &req)

		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "tools/list":
			json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"tools": []map[string]string{
						{"name": "list_repos", "description": "List repos"},
						{"name": "delete_repo", "description": "Delete repo"},
					},
				},
			})
		case "tools/call":
			json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"content": []map[string]string{{"text": "ok"}}},
			})
		default:
			json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{},
			})
		}
	}))
}

func setupGateway(t *testing.T, caller *identity.Caller, backendURL string) (*Gateway, http.Handler) {
	t.Helper()
	cfg := &config.Config{
		Hostname: "test",
		Tailnet:  "example.ts.net",
		Servers: map[string]config.Server{
			"gitea": {URL: backendURL, Transport: "streamable-http"},
		},
		Policies: []config.Policy{
			{
				Name:  "admin",
				Match: config.Match{Identity: []string{"admin@user"}},
				Allow: []string{"*"},
			},
			{
				Name:      "agent",
				Match:     config.Match{Tags: []string{"tag:ai-agent"}},
				Allow:     []string{"gitea"},
				DenyTools: []string{"delete_*"},
			},
			{
				Name:  "deny-all",
				Match: config.Match{Identity: []string{"*"}},
				Deny:  []string{"*"},
			},
		},
	}
	pol := policy.NewEngine(cfg.Policies)
	aud, err := audit.NewLogger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { aud.Close() })

	ident := &mockIdentifier{caller: caller}
	gw := New(cfg, ident, pol, aud)
	return gw, gw.Handler()
}

func TestHealthz(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{UserLogin: "admin@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["status"] != "ok" {
		t.Errorf("status = %q", resp["status"])
	}
}

func TestIndexRedirect(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{UserLogin: "admin@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 302 {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/ui/" {
		t.Errorf("Location = %q, want /ui/", loc)
	}
}

func TestServersEndpoint(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{UserLogin: "admin@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/servers", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var servers []map[string]any
	json.Unmarshal(rec.Body.Bytes(), &servers)
	if len(servers) != 1 {
		t.Fatalf("expected 1 server, got %d", len(servers))
	}
	if servers[0]["name"] != "gitea" {
		t.Errorf("server name = %v", servers[0]["name"])
	}
}

func TestMCPProxyAllowed(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{UserLogin: "admin@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	result, _ := resp["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	if len(tools) != 2 {
		t.Errorf("expected 2 tools, got %d", len(tools))
	}
}

func TestMCPProxyDeniedServer(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// stranger matches deny-all policy
	caller := &identity.Caller{UserLogin: "stranger@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 403 {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestMCPProxyDeniedTool(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// agent can access gitea but delete_* is denied
	caller := &identity.Caller{Node: "owl", Tags: []string{"tag:ai-agent"}, IsTagged: true}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_repo"}}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 403 {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestMCPProxyAllowedTool(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{Node: "owl", Tags: []string{"tag:ai-agent"}, IsTagged: true}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_repos"}}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestMCPProxyUnknownServer(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{UserLogin: "admin@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("POST", "/nonexistent/mcp", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestMCPProxyUnauthorized(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	cfg := &config.Config{
		Hostname: "test",
		Tailnet:  "example.ts.net",
		Servers:  map[string]config.Server{"gitea": {URL: backend.URL, Transport: "streamable-http"}},
		Policies: []config.Policy{{Name: "deny", Match: config.Match{Identity: []string{"*"}}, Deny: []string{"*"}}},
	}
	pol := policy.NewEngine(cfg.Policies)
	aud, _ := audit.NewLogger(t.TempDir())
	defer aud.Close()
	ident := &mockIdentifier{err: http.ErrNoCookie} // simulate identity failure
	gw := New(cfg, ident, pol, aud)
	handler := gw.Handler()

	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 401 {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestMCPProxyWithGrants(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// Caller with grants — should use grants, not YAML policy
	caller := &identity.Caller{
		UserLogin: "stranger@user", // would be denied by YAML
		Node:      "test",
		Caps: tailcfg.PeerCapMap{
			policy.MCPCapability("example.ts.net"): {
				tailcfg.RawMessage(`{"servers":["gitea"],"admin":true}`),
			},
		},
	}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	// Should be allowed via grants even though YAML would deny
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200 (grants should override YAML deny)", rec.Code)
	}
}

func TestMCPProxyGrantsDenyTool(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{
		UserLogin: "stranger@user",
		Node:      "test",
		Caps: tailcfg.PeerCapMap{
			policy.MCPCapability("example.ts.net"): {
				tailcfg.RawMessage(`{"servers":["gitea"],"denyTools":["delete_*"]}`),
			},
		},
	}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_repo"}}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 403 {
		t.Fatalf("status = %d, want 403 (grant denyTools)", rec.Code)
	}
}

func TestMCPToolsListFiltering(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// Agent with deny_tools should get filtered tools/list
	caller := &identity.Caller{Node: "owl", Tags: []string{"tag:ai-agent"}, IsTagged: true}
	_, handler := setupGateway(t, caller, backend.URL)

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}

	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	result, _ := resp["result"].(map[string]any)
	tools, _ := result["tools"].([]any)

	// delete_repo should be filtered out
	for _, tool := range tools {
		tm, _ := tool.(map[string]any)
		if tm["name"] == "delete_repo" {
			t.Error("delete_repo should have been filtered from tools/list")
		}
	}
	if len(tools) != 1 {
		t.Errorf("expected 1 tool after filtering, got %d", len(tools))
	}
}

func TestMCPProxyWithRecording(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	caller := &identity.Caller{
		UserLogin: "test@user",
		Node:      "test",
		Caps: tailcfg.PeerCapMap{
			policy.MCPCapability("example.ts.net"): {
				tailcfg.RawMessage(`{"servers":["gitea"],"record":true}`),
			},
		},
	}

	cfg := &config.Config{
		Hostname: "test",
		Tailnet:  "example.ts.net",
		Servers:  map[string]config.Server{"gitea": {URL: backend.URL, Transport: "streamable-http"}},
		Policies: []config.Policy{{Name: "deny", Match: config.Match{Identity: []string{"*"}}, Deny: []string{"*"}}},
	}
	pol := policy.NewEngine(cfg.Policies)
	aud, _ := audit.NewLogger(t.TempDir())
	defer aud.Close()
	ident := &mockIdentifier{caller: caller}
	gw := New(cfg, ident, pol, aud)
	handler := gw.Handler()

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_repos"}}`
	req := httptest.NewRequest("POST", "/gitea/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}

	// Check that a recording was created
	rows, _ := aud.Query(audit.QueryParams{Limit: 1})
	if len(rows) == 0 {
		t.Fatal("expected audit entry")
	}

	recording, err := aud.GetRecording(rows[0].ID)
	if err != nil {
		t.Fatalf("GetRecording: %v", err)
	}
	if recording.Request == "" {
		t.Error("recording request should not be empty")
	}
	if recording.Response == "" {
		t.Error("recording response should not be empty")
	}
}

func TestAuditEndpointAdminOnly(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// Non-admin
	caller := &identity.Caller{UserLogin: "stranger@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/ui/audit", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 403 {
		t.Fatalf("non-admin audit: status = %d, want 403", rec.Code)
	}
}

func TestAuditEndpointGrantsAdmin(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// Admin via grants (not in YAML adminIDs)
	caller := &identity.Caller{
		UserLogin: "stranger@user",
		Node:      "test",
		Caps: tailcfg.PeerCapMap{
			policy.MCPCapability("example.ts.net"): {
				tailcfg.RawMessage(`{"servers":["*"],"admin":true}`),
			},
		},
	}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/ui/audit", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	// Should be allowed via grants admin
	if rec.Code != 200 {
		t.Fatalf("grants-admin audit: status = %d, want 200", rec.Code)
	}
}

func TestDiscover(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// Admin can access all servers
	caller := &identity.Caller{UserLogin: "admin@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/discover", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	servers, _ := resp["servers"].([]any)
	if len(servers) != 1 || servers[0] != "gitea" {
		t.Errorf("servers = %v, want [gitea]", servers)
	}
}

func TestDiscoverDenied(t *testing.T) {
	backend := fakeMCPBackend()
	defer backend.Close()

	// Stranger is denied all servers
	caller := &identity.Caller{UserLogin: "stranger@user", Node: "test"}
	_, handler := setupGateway(t, caller, backend.URL)

	req := httptest.NewRequest("GET", "/discover", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp map[string]any
	json.Unmarshal(rec.Body.Bytes(), &resp)
	servers, _ := resp["servers"].([]any)
	if servers != nil && len(servers) > 0 {
		t.Errorf("denied user should see no servers, got %v", servers)
	}
}

func TestFilterToolsList(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"result":{"tools":[
		{"name":"list_repos"},{"name":"delete_branch"},{"name":"delete_file"},{"name":"create_issue"}
	]}}`)

	filtered := filterToolsList(body, []string{"delete_*"})
	var resp map[string]any
	json.Unmarshal(filtered, &resp)
	result, _ := resp["result"].(map[string]any)
	tools, _ := result["tools"].([]any)

	if len(tools) != 2 {
		t.Errorf("expected 2 tools after filtering, got %d", len(tools))
	}
	for _, tool := range tools {
		tm, _ := tool.(map[string]any)
		if strings.HasPrefix(tm["name"].(string), "delete_") {
			t.Errorf("tool %q should have been filtered", tm["name"])
		}
	}
}

func TestFilterToolsListInvalidJSON(t *testing.T) {
	body := []byte(`not json`)
	result := filterToolsList(body, []string{"delete_*"})
	if string(result) != "not json" {
		t.Error("invalid JSON should be returned as-is")
	}
}

func TestMatchGlob(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"delete_*", "delete_branch", true},
		{"delete_*", "delete_file", true},
		{"delete_*", "list_repos", false},
		{"exact", "exact", true},
		{"exact", "other", false},
		{"*", "anything", true},
	}
	for _, tt := range tests {
		if got := matchGlob(tt.pattern, tt.name); got != tt.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", tt.pattern, tt.name, got, tt.want)
		}
	}
}
