package policy

import (
	"testing"

	"github.com/slanos/turnscale/internal/config"
	"github.com/slanos/turnscale/internal/identity"
)

func testPolicies() []config.Policy {
	return []config.Policy{
		{
			Name:  "admin-full-access",
			Match: config.Match{Identity: []string{"scott@github"}},
			Allow: []string{"*"},
		},
		{
			Name:      "ai-agents",
			Match:     config.Match{Tags: []string{"tag:ai-agent"}},
			Allow:     []string{"gitea", "nomad", "matrix"},
			DenyTools: []string{"mcp__gitea__delete_*"},
		},
		{
			Name:  "default-deny",
			Match: config.Match{Identity: []string{"*"}},
			Deny:  []string{"*"},
		},
	}
}

func TestEvalServerAdmin(t *testing.T) {
	e := NewEngine(testPolicies())
	caller := &identity.Caller{UserLogin: "scott@github", Node: "little-mac"}

	for _, server := range []string{"gitea", "nomad", "matrix", "anything"} {
		if d := e.EvalServer(caller, server); d != Allow {
			t.Errorf("admin access to %q = %v, want Allow", server, d)
		}
	}
}

func TestEvalServerTaggedAgent(t *testing.T) {
	e := NewEngine(testPolicies())
	caller := &identity.Caller{
		Node:     "owl",
		Tags:     []string{"tag:ai-agent"},
		IsTagged: true,
	}

	if d := e.EvalServer(caller, "gitea"); d != Allow {
		t.Error("agent access to gitea: want Allow")
	}
	if d := e.EvalServer(caller, "nomad"); d != Allow {
		t.Error("agent access to nomad: want Allow")
	}
	if d := e.EvalServer(caller, "omada"); d != Deny {
		t.Error("agent access to omada: want Deny (not in allow list)")
	}
}

func TestEvalServerDefaultDeny(t *testing.T) {
	e := NewEngine(testPolicies())
	caller := &identity.Caller{UserLogin: "stranger@github", Node: "unknown"}

	if d := e.EvalServer(caller, "gitea"); d != Deny {
		t.Error("stranger access to gitea: want Deny")
	}
}

func TestEvalToolDenyPattern(t *testing.T) {
	e := NewEngine(testPolicies())
	caller := &identity.Caller{
		Node:     "owl",
		Tags:     []string{"tag:ai-agent"},
		IsTagged: true,
	}

	if d := e.EvalTool(caller, "gitea", "mcp__gitea__list_repos"); d != Allow {
		t.Error("agent gitea list_repos: want Allow")
	}
	if d := e.EvalTool(caller, "gitea", "mcp__gitea__delete_branch"); d != Deny {
		t.Error("agent gitea delete_branch: want Deny")
	}
	if d := e.EvalTool(caller, "gitea", "mcp__gitea__delete_file"); d != Deny {
		t.Error("agent gitea delete_file: want Deny")
	}
}

func TestDeniedTools(t *testing.T) {
	e := NewEngine(testPolicies())
	agent := &identity.Caller{
		Node:     "owl",
		Tags:     []string{"tag:ai-agent"},
		IsTagged: true,
	}
	admin := &identity.Caller{UserLogin: "scott@github", Node: "little-mac"}

	if tools := e.DeniedTools(agent, "gitea"); len(tools) != 1 {
		t.Errorf("agent denied tools for gitea = %v, want 1 pattern", tools)
	}
	if tools := e.DeniedTools(admin, "gitea"); len(tools) != 0 {
		t.Errorf("admin denied tools for gitea = %v, want 0", tools)
	}
}

func TestFirstMatch(t *testing.T) {
	e := NewEngine(testPolicies())

	admin := &identity.Caller{UserLogin: "scott@github", Node: "little-mac"}
	if idx := e.FirstMatch(admin); idx != 0 {
		t.Errorf("admin FirstMatch = %d, want 0", idx)
	}

	agent := &identity.Caller{Node: "owl", Tags: []string{"tag:ai-agent"}, IsTagged: true}
	if idx := e.FirstMatch(agent); idx != 1 {
		t.Errorf("agent FirstMatch = %d, want 1", idx)
	}

	stranger := &identity.Caller{UserLogin: "stranger@github", Node: "unknown"}
	if idx := e.FirstMatch(stranger); idx != 2 {
		t.Errorf("stranger FirstMatch = %d, want 2 (default-deny matches *)", idx)
	}

	// Empty caller with no matching policies (impossible with default-deny, but test logic)
	noMatch := NewEngine([]config.Policy{
		{Name: "specific", Match: config.Match{Identity: []string{"specific@user"}}},
	})
	if idx := noMatch.FirstMatch(stranger); idx != -1 {
		t.Errorf("no-match FirstMatch = %d, want -1", idx)
	}
}

func TestMatchGlob(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"mcp__gitea__delete_*", "mcp__gitea__delete_branch", true},
		{"mcp__gitea__delete_*", "mcp__gitea__delete_file", true},
		{"mcp__gitea__delete_*", "mcp__gitea__list_repos", false},
		{"exact_match", "exact_match", true},
		{"exact_match", "not_match", false},
	}
	for _, tt := range tests {
		if got := matchGlob(tt.pattern, tt.name); got != tt.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", tt.pattern, tt.name, got, tt.want)
		}
	}
}
