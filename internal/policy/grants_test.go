package policy

import (
	"testing"

	"github.com/slanos/turnscale/internal/identity"
	"tailscale.com/tailcfg"
)

const testTailnet = "example.ts.net"

func TestParseGrantsNil(t *testing.T) {
	caller := &identity.Caller{UserLogin: "test@user"}
	if g := ParseGrants(caller, testTailnet); g != nil {
		t.Error("expected nil grants for caller without caps")
	}
}

func TestParseGrantsBasic(t *testing.T) {
	raw := tailcfg.RawMessage(`{"servers":["gitea","nomad"],"denyTools":["delete_*"],"admin":true,"record":true}`)
	caller := &identity.Caller{
		UserLogin: "admin@user",
		Caps: tailcfg.PeerCapMap{
			MCPCapability(testTailnet): {raw},
		},
	}

	g := ParseGrants(caller, testTailnet)
	if g == nil {
		t.Fatal("expected grants")
	}
	if !g.Admin {
		t.Error("expected admin=true")
	}
	if !g.Record {
		t.Error("expected record=true")
	}
	if len(g.Servers) != 2 {
		t.Errorf("expected 2 servers, got %d", len(g.Servers))
	}
}

func TestParseGrantsUnion(t *testing.T) {
	r1 := tailcfg.RawMessage(`{"servers":["gitea"],"admin":false}`)
	r2 := tailcfg.RawMessage(`{"servers":["nomad"],"admin":true}`)
	caller := &identity.Caller{
		UserLogin: "test@user",
		Caps: tailcfg.PeerCapMap{
			MCPCapability(testTailnet): {r1, r2},
		},
	}

	g := ParseGrants(caller, testTailnet)
	if g == nil {
		t.Fatal("expected grants")
	}
	if !g.Admin {
		t.Error("admin should be true (unioned)")
	}
	if len(g.Servers) != 2 {
		t.Errorf("expected 2 servers (union), got %d", len(g.Servers))
	}
}

func TestGrantEvalServer(t *testing.T) {
	g := &MCPGrant{Servers: []string{"gitea", "nomad"}}

	if g.EvalServer("gitea") != Allow {
		t.Error("gitea should be allowed")
	}
	if g.EvalServer("omada") != Deny {
		t.Error("omada should be denied")
	}
}

func TestGrantEvalServerWildcard(t *testing.T) {
	g := &MCPGrant{Servers: []string{"*"}}

	if g.EvalServer("anything") != Allow {
		t.Error("wildcard should allow anything")
	}
}

func TestGrantEvalTool(t *testing.T) {
	g := &MCPGrant{
		Servers:   []string{"gitea"},
		DenyTools: []string{"delete_*"},
	}

	if g.EvalTool("gitea", "list_repos") != Allow {
		t.Error("list_repos should be allowed")
	}
	if g.EvalTool("gitea", "delete_branch") != Deny {
		t.Error("delete_branch should be denied")
	}
	if g.EvalTool("nomad", "list_jobs") != Deny {
		t.Error("nomad should be denied (server not in grant)")
	}
}
