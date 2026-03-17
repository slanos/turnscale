package policy

import (
	"encoding/json"

	"github.com/slanos/turnscale/internal/identity"
	"tailscale.com/tailcfg"
)

// MCPCapability returns the Tailscale grant capability name for MCP access.
// Uses the tailnet domain as namespace (tailscale.com/cap/* is reserved by Tailscale).
func MCPCapability(tailnet string) tailcfg.PeerCapability {
	return tailcfg.PeerCapability(tailnet + "/cap/mcp")
}

// MCPGrant represents an MCP access grant from a Tailscale ACL grants block.
// Multiple grants for the same caller are unioned.
type MCPGrant struct {
	Servers   []string `json:"servers"`   // ["gitea","nomad"] or ["*"]
	DenyTools []string `json:"denyTools"` // ["delete_*"]
	Admin     bool     `json:"admin"`
	Record    bool     `json:"record"` // enable session recording
}

// ParseGrants extracts MCP grants from a caller's Tailscale capability map.
// Returns nil if no MCP grants are present.
func ParseGrants(caller *identity.Caller, tailnet string) *MCPGrant {
	if caller.Caps == nil {
		return nil
	}

	cap := MCPCapability(tailnet)
	raw, ok := caller.Caps[cap]
	if !ok || len(raw) == 0 {
		return nil
	}

	// Union all grant entries
	merged := &MCPGrant{}
	for _, r := range raw {
		var g MCPGrant
		if err := json.Unmarshal([]byte(r), &g); err != nil {
			continue
		}
		merged.Servers = append(merged.Servers, g.Servers...)
		merged.DenyTools = append(merged.DenyTools, g.DenyTools...)
		if g.Admin {
			merged.Admin = true
		}
		if g.Record {
			merged.Record = true
		}
	}

	if len(merged.Servers) == 0 {
		return nil
	}

	return merged
}

// EvalServerGrant checks if the grant allows access to the named server.
func (g *MCPGrant) EvalServer(server string) Decision {
	for _, s := range g.Servers {
		if s == "*" || s == server {
			return Allow
		}
	}
	return Deny
}

// EvalToolGrant checks if the grant allows the named tool on the named server.
func (g *MCPGrant) EvalTool(server, tool string) Decision {
	if g.EvalServer(server) == Deny {
		return Deny
	}
	for _, pattern := range g.DenyTools {
		if matchGlob(pattern, tool) {
			return Deny
		}
	}
	return Allow
}

// DeniedToolPatterns returns the deny_tools patterns from this grant.
func (g *MCPGrant) DeniedToolPatterns() []string {
	return g.DenyTools
}
