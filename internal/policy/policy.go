package policy

import (
	"path"

	"github.com/slanos/turnscale/internal/config"
	"github.com/slanos/turnscale/internal/identity"
)

// Decision is the result of a policy evaluation.
type Decision int

const (
	// Deny means the request is not allowed.
	Deny Decision = iota
	// Allow means the request is allowed.
	Allow
)

// Engine evaluates access policies against caller identities.
type Engine struct {
	policies []config.Policy
}

// NewEngine creates a policy engine from config policies.
func NewEngine(policies []config.Policy) *Engine {
	return &Engine{policies: policies}
}

// EvalServer checks if the caller is allowed to access the named server.
// Returns Allow if any matching policy allows the server and no matching
// policy denies it. Policies are evaluated top-to-bottom, first match wins.
func (e *Engine) EvalServer(caller *identity.Caller, server string) Decision {
	for _, p := range e.policies {
		if !matchesCaller(p.Match, caller) {
			continue
		}
		// First matching policy wins
		if matchesServer(p.Deny, server) {
			return Deny
		}
		if matchesServer(p.Allow, server) {
			return Allow
		}
		// Policy matched the identity but didn't say anything about this server.
		// Continue to next policy.
	}
	// No policy matched — default deny.
	return Deny
}

// EvalTool checks if the caller is allowed to call the named tool on the named server.
// This is checked after EvalServer — if the server is denied, the tool is irrelevant.
func (e *Engine) EvalTool(caller *identity.Caller, server, tool string) Decision {
	for _, p := range e.policies {
		if !matchesCaller(p.Match, caller) {
			continue
		}
		// Check if this policy allows the server first
		if matchesServer(p.Deny, server) {
			return Deny
		}
		if !matchesServer(p.Allow, server) {
			continue
		}
		// Server is allowed — check tool deny list
		for _, pattern := range p.DenyTools {
			if matchGlob(pattern, tool) {
				return Deny
			}
		}
		return Allow
	}
	return Deny
}

// DeniedTools returns the list of tool deny patterns for the first matching
// policy that allows the given server. Used to filter tools/list responses.
func (e *Engine) DeniedTools(caller *identity.Caller, server string) []string {
	for _, p := range e.policies {
		if !matchesCaller(p.Match, caller) {
			continue
		}
		if matchesServer(p.Deny, server) {
			return nil
		}
		if matchesServer(p.Allow, server) {
			return p.DenyTools
		}
	}
	return nil
}

// FirstMatch returns the index of the first policy matching the caller, or -1.
func (e *Engine) FirstMatch(caller *identity.Caller) int {
	for i, p := range e.policies {
		if matchesCaller(p.Match, caller) {
			return i
		}
	}
	return -1
}

func matchesCaller(m config.Match, caller *identity.Caller) bool {
	// Match by identity (user login)
	for _, id := range m.Identity {
		if id == "*" {
			return true
		}
		if caller.UserLogin == id {
			return true
		}
	}
	// Match by tag
	for _, tag := range m.Tags {
		for _, ct := range caller.Tags {
			if ct == tag {
				return true
			}
		}
	}
	return false
}

func matchesServer(list []string, server string) bool {
	for _, s := range list {
		if s == "*" || s == server {
			return true
		}
	}
	return false
}

// matchGlob does simple glob matching (only supports trailing *).
func matchGlob(pattern, name string) bool {
	matched, err := path.Match(pattern, name)
	if err != nil {
		// Fall back to prefix match for patterns like "mcp__gitea__delete_*"
		if idx := len(pattern) - 1; idx >= 0 && pattern[idx] == '*' {
			return len(name) >= idx && name[:idx] == pattern[:idx]
		}
		return false
	}
	return matched
}
