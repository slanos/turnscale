package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/slanos/turnscale/internal/audit"
	"github.com/slanos/turnscale/internal/config"
	"github.com/slanos/turnscale/internal/identity"
	"github.com/slanos/turnscale/internal/policy"
	"github.com/slanos/turnscale/internal/ui"
)

// Gateway is the core HTTP handler that proxies MCP requests to backends.
type Gateway struct {
	cfg      *config.Config
	ident    identity.Identifier
	policy   *policy.Engine
	audit    *audit.Logger
	client   *http.Client
	adminIDs map[string]bool // identities that can access /ui/audit
	ui       *ui.UI
}

// New creates a new Gateway.
func New(cfg *config.Config, ident identity.Identifier, pol *policy.Engine, aud *audit.Logger) *Gateway {
	// Build admin identity set from the first policy that allows "*"
	adminIDs := map[string]bool{}
	for _, p := range cfg.Policies {
		for _, a := range p.Allow {
			if a == "*" {
				for _, id := range p.Match.Identity {
					if id != "*" {
						adminIDs[id] = true
					}
				}
			}
		}
	}

	return &Gateway{
		cfg:      cfg,
		ident:    ident,
		policy:   pol,
		audit:    aud,
		client:   &http.Client{Timeout: 120 * time.Second},
		adminIDs: adminIDs,
		ui:       ui.New(cfg, ident, pol, aud, adminIDs),
	}
}

// Handler returns the top-level HTTP handler.
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", g.handleHealthz)
	mux.HandleFunc("GET /discover", g.handleDiscover)
	mux.HandleFunc("GET /servers", g.handleServers)
	mux.HandleFunc("GET /ui/audit", g.handleAudit)
	mux.HandleFunc("GET /ui/{$}", g.ui.HandleDashboard)
	mux.HandleFunc("POST /ui/servers", g.ui.HandleAddServer)
	mux.HandleFunc("POST /ui/servers/delete", g.ui.HandleDeleteServer)
	mux.HandleFunc("POST /ui/servers/edit", g.ui.HandleEditServer)
	mux.HandleFunc("GET /ui/session/{id}", g.ui.HandleSession)
	mux.HandleFunc("GET /{server}/mcp", g.handleMCP)
	mux.HandleFunc("POST /{server}/mcp", g.handleMCP)
	mux.HandleFunc("DELETE /{server}/mcp", g.handleMCP)
	mux.HandleFunc("GET /", g.handleIndex)
	return mux
}

func (g *Gateway) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/ui/", http.StatusFound)
}

func (g *Gateway) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (g *Gateway) handleDiscover(w http.ResponseWriter, r *http.Request) {
	caller := g.identifyOrReject(w, r)
	if caller == nil {
		return
	}
	grant := policy.ParseGrants(caller, g.cfg.Tailnet)
	srvs := g.ui.Servers()
	var servers []string
	for name := range srvs {
		allowed := false
		if grant != nil {
			allowed = grant.EvalServer(name) == policy.Allow
		} else {
			allowed = g.policy.EvalServer(caller, name) == policy.Allow
		}
		if allowed {
			servers = append(servers, name)
		}
	}
	sort.Strings(servers)
	writeJSON(w, http.StatusOK, map[string]any{
		"servers": servers,
		"base":    fmt.Sprintf("http://%s.%s", g.ui.Hostname(), g.cfg.Tailnet),
	})
}

func (g *Gateway) handleServers(w http.ResponseWriter, r *http.Request) {
	caller := g.identifyOrReject(w, r)
	if caller == nil {
		return
	}

	grant := policy.ParseGrants(caller, g.cfg.Tailnet)
	type serverInfo struct {
		Name      string `json:"name"`
		URL       string `json:"url"`
		Transport string `json:"transport"`
		Allowed   bool   `json:"allowed"`
	}
	srvs := g.ui.Servers()
	var servers []serverInfo
	for name, srv := range srvs {
		allowed := false
		if grant != nil {
			allowed = grant.EvalServer(name) == policy.Allow
		} else {
			allowed = g.policy.EvalServer(caller, name) == policy.Allow
		}
		servers = append(servers, serverInfo{
			Name:      name,
			URL:       fmt.Sprintf("/%s/mcp", name),
			Transport: srv.Transport,
			Allowed:   allowed,
		})
	}
	writeJSON(w, http.StatusOK, servers)
}

func (g *Gateway) handleAudit(w http.ResponseWriter, r *http.Request) {
	caller := g.identifyOrReject(w, r)
	if caller == nil {
		return
	}
	// Admin check: YAML adminIDs or grants admin flag
	isAdmin := g.adminIDs[caller.UserLogin]
	if !isAdmin {
		if grant := policy.ParseGrants(caller, g.cfg.Tailnet); grant != nil {
			isAdmin = grant.Admin
		}
	}
	if !isAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin access required"})
		return
	}
	audit.UIHandler(g.audit)(w, r)
}

func (g *Gateway) handleMCP(w http.ResponseWriter, r *http.Request) {
	serverName := r.PathValue("server")
	srvs := g.ui.Servers()
	srv, ok := srvs[serverName]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown server: " + serverName})
		return
	}

	caller := g.identifyOrReject(w, r)
	if caller == nil {
		return
	}

	// Check server-level access — grants take priority over YAML policy
	grant := policy.ParseGrants(caller, g.cfg.Tailnet)
	serverAllowed := false
	if grant != nil {
		serverAllowed = grant.EvalServer(serverName) == policy.Allow
	} else {
		serverAllowed = g.policy.EvalServer(caller, serverName) == policy.Allow
	}
	if !serverAllowed {
		slog.Warn("access denied", "caller", caller.String(), "server", serverName)
		g.audit.Log(audit.Entry{
			Caller:   caller.String(),
			CallerIP: caller.TailscaleIP,
			Node:     caller.Node,
			Tags:     strings.Join(caller.Tags, ","),
			Server:   serverName,
			Method:   r.Method,
			Status:   "denied",
		})
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "access denied"})
		return
	}

	// Determine if this caller's sessions should be recorded
	shouldRecord := grant != nil && grant.Record

	start := time.Now()

	switch r.Method {
	case http.MethodGet:
		// SSE stream — proxy transparently
		g.proxySSE(w, r, srv, caller, serverName)
	case http.MethodPost:
		// JSON-RPC proxy
		g.proxyJSONRPC(w, r, srv, caller, serverName, start, grant, shouldRecord)
	case http.MethodDelete:
		// Session termination — proxy DELETE to backend
		g.proxyDelete(w, r, srv, caller, serverName)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// jsonRPCRequest is a minimal JSON-RPC request structure for extracting method/tool info.
type jsonRPCRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// toolCallParams extracts the tool name from tools/call params.
type toolCallParams struct {
	Name string `json:"name"`
}

const maxRequestBody = 10 << 20 // 10MB

func (g *Gateway) proxyJSONRPC(w http.ResponseWriter, r *http.Request, srv config.Server, caller *identity.Caller, serverName string, start time.Time, grant *policy.MCPGrant, record bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read body"})
		return
	}

	// Parse to extract method and optional tool name
	var rpcReq jsonRPCRequest
	json.Unmarshal(body, &rpcReq) // best-effort — we proxy even if we can't parse

	toolName := ""
	if rpcReq.Method == "tools/call" {
		var params toolCallParams
		json.Unmarshal(rpcReq.Params, &params)
		toolName = params.Name

		// Check tool-level access — grants take priority
		toolDenied := false
		if grant != nil {
			toolDenied = toolName != "" && grant.EvalTool(serverName, toolName) == policy.Deny
		} else {
			toolDenied = toolName != "" && g.policy.EvalTool(caller, serverName, toolName) == policy.Deny
		}
		if toolDenied {
			slog.Warn("tool denied", "caller", caller.String(), "server", serverName, "tool", toolName)
			g.audit.Log(audit.Entry{
				Caller:   caller.String(),
				CallerIP: caller.TailscaleIP,
				Node:     caller.Node,
				Tags:     strings.Join(caller.Tags, ","),
				Server:   serverName,
				Method:   rpcReq.Method,
				Tool:     toolName,
				Status:   "denied",
			})
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "tool access denied: " + toolName})
			return
		}
	}

	// Filter tools/list response to remove denied tools
	filterTools := false
	deniedPatterns := []string{}
	if rpcReq.Method == "tools/list" {
		if grant != nil {
			deniedPatterns = grant.DeniedToolPatterns()
		} else {
			deniedPatterns = g.policy.DeniedTools(caller, serverName)
		}
		filterTools = len(deniedPatterns) > 0
	}

	// Proxy to backend
	proxyReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, srv.URL, strings.NewReader(string(body)))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "proxy request failed"})
		return
	}
	proxyReq.Header.Set("Content-Type", "application/json")
	// Forward MCP-relevant headers (except Accept — we always force the correct value below)
	if v := r.Header.Get("Mcp-Session-Id"); v != "" {
		proxyReq.Header.Set("Mcp-Session-Id", v)
	}
	// Streamable HTTP POST requires both MIME types in Accept regardless of what the client sent
	proxyReq.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := g.client.Do(proxyReq)
	if err != nil {
		latency := time.Since(start).Milliseconds()
		g.audit.Log(audit.Entry{
			Caller:    caller.String(),
			CallerIP:  caller.TailscaleIP,
			Node:      caller.Node,
			Tags:      strings.Join(caller.Tags, ","),
			Server:    serverName,
			Method:    rpcReq.Method,
			Tool:      toolName,
			LatencyMs: latency,
			Status:    "error",
			Error:     err.Error(),
		})
		slog.Error("backend error", "server", serverName, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "backend unavailable"})
		return
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "reading backend response"})
		return
	}

	latency := time.Since(start).Milliseconds()

	// Filter tools/list if needed
	if filterTools {
		respBody = filterToolsList(respBody, deniedPatterns)
	}

	// Audit log
	status := "ok"
	errMsg := ""
	if resp.StatusCode >= 400 {
		status = "error"
		errMsg = string(respBody)
		if len(errMsg) > 200 {
			errMsg = errMsg[:200]
		}
	}
	entry := audit.Entry{
		Caller:    caller.String(),
		CallerIP:  caller.TailscaleIP,
		Node:      caller.Node,
		Tags:      strings.Join(caller.Tags, ","),
		Server:    serverName,
		Method:    rpcReq.Method,
		Tool:      toolName,
		LatencyMs: latency,
		Status:    status,
		Error:     errMsg,
	}
	if record {
		g.audit.LogWithRecording(entry, body, respBody)
	} else {
		g.audit.Log(entry)
	}

	// Forward response
	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.WriteHeader(resp.StatusCode)
	w.Write(respBody)
}

func (g *Gateway) proxyDelete(w http.ResponseWriter, r *http.Request, srv config.Server, caller *identity.Caller, serverName string) {
	proxyReq, err := http.NewRequestWithContext(r.Context(), http.MethodDelete, srv.URL, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "proxy request failed"})
		return
	}
	if sid := r.Header.Get("Mcp-Session-Id"); sid != "" {
		proxyReq.Header.Set("Mcp-Session-Id", sid)
	}

	resp, err := g.client.Do(proxyReq)
	if err != nil {
		slog.Error("backend error", "server", serverName, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "backend unavailable"})
		return
	}
	defer resp.Body.Close()

	g.audit.Log(audit.Entry{
		Caller:   caller.String(),
		CallerIP: caller.TailscaleIP,
		Node:     caller.Node,
		Tags:     strings.Join(caller.Tags, ","),
		Server:   serverName,
		Method:   "DELETE",
		Status:   "ok",
	})

	body, _ := io.ReadAll(resp.Body)
	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.WriteHeader(resp.StatusCode)
	w.Write(body)
}

func (g *Gateway) proxySSE(w http.ResponseWriter, r *http.Request, srv config.Server, caller *identity.Caller, serverName string) {
	// Proxy GET request to backend for SSE
	proxyReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "proxy request failed"})
		return
	}
	// Forward MCP-relevant headers (except Accept — we always force the correct value below)
	for _, h := range []string{"Last-Event-ID", "Mcp-Session-Id"} {
		if v := r.Header.Get(h); v != "" {
			proxyReq.Header.Set(h, v)
		}
	}
	// SSE GET requires text/event-stream in Accept regardless of what the client sent
	proxyReq.Header.Set("Accept", "text/event-stream")

	resp, err := g.client.Do(proxyReq)
	if err != nil {
		g.audit.Log(audit.Entry{
			Caller:   caller.String(),
			CallerIP: caller.TailscaleIP,
			Node:     caller.Node,
			Tags:     strings.Join(caller.Tags, ","),
			Server:   serverName,
			Method:   "SSE",
			Status:   "error",
			Error:    err.Error(),
		})
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "backend SSE error"})
		return
	}
	defer resp.Body.Close()

	g.audit.Log(audit.Entry{
		Caller:   caller.String(),
		CallerIP: caller.TailscaleIP,
		Node:     caller.Node,
		Tags:     strings.Join(caller.Tags, ","),
		Server:   serverName,
		Method:   "SSE",
		Status:   "ok",
	})

	// Forward headers
	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.WriteHeader(resp.StatusCode)

	// Stream response body
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			w.Write(buf[:n])
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

func (g *Gateway) identifyOrReject(w http.ResponseWriter, r *http.Request) *identity.Caller {
	caller, err := g.ident.Identify(r)
	if err != nil {
		slog.Error("identity extraction failed", "error", err, "remote", r.RemoteAddr)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "identity unknown"})
		return nil
	}
	return caller
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// filterToolsList removes denied tools from a tools/list JSON-RPC response.
func filterToolsList(body []byte, deniedPatterns []string) []byte {
	var resp map[string]any
	if err := json.Unmarshal(body, &resp); err != nil {
		return body
	}

	result, ok := resp["result"].(map[string]any)
	if !ok {
		return body
	}

	tools, ok := result["tools"].([]any)
	if !ok {
		return body
	}

	filtered := make([]any, 0, len(tools))
	for _, t := range tools {
		tool, ok := t.(map[string]any)
		if !ok {
			filtered = append(filtered, t)
			continue
		}
		name, _ := tool["name"].(string)
		denied := false
		for _, pattern := range deniedPatterns {
			if matchGlob(pattern, name) {
				denied = true
				break
			}
		}
		if !denied {
			filtered = append(filtered, t)
		}
	}

	result["tools"] = filtered
	resp["result"] = result
	out, err := json.Marshal(resp)
	if err != nil {
		return body
	}
	return out
}

// matchGlob matches a glob pattern with trailing * support.
func matchGlob(pattern, name string) bool {
	if idx := len(pattern) - 1; idx >= 0 && pattern[idx] == '*' {
		return strings.HasPrefix(name, pattern[:idx])
	}
	return pattern == name
}
