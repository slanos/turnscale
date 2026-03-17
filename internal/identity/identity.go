package identity

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/tailcfg"
)

type contextKey struct{}

// Caller represents the Tailscale identity of an incoming request.
type Caller struct {
	// UserLogin is the Tailscale user login (e.g. "alice@github").
	UserLogin string
	// DisplayName is the user's display name.
	DisplayName string
	// Node is the hostname of the connecting Tailscale node.
	Node string
	// TailscaleIP is the Tailscale IP of the connecting node.
	TailscaleIP string
	// Tags are the ACL tags on the connecting node (e.g. ["tag:ai-agent"]).
	Tags []string
	// IsTagged is true if the node uses tags (no user identity).
	IsTagged bool
	// Caps holds Tailscale ACL grant capabilities for this caller.
	Caps tailcfg.PeerCapMap
	// NodeID is the stable node ID.
	NodeID string
}

// String returns a human-readable identity string.
func (c *Caller) String() string {
	if c.IsTagged {
		return fmt.Sprintf("%s (%s)", c.Node, strings.Join(c.Tags, ","))
	}
	return fmt.Sprintf("%s@%s", c.UserLogin, c.Node)
}

// Identifier is the interface for extracting caller identity from requests.
type Identifier interface {
	Identify(r *http.Request) (*Caller, error)
}

// TailscaleIdentifier extracts identity using the tsnet LocalClient.
type TailscaleIdentifier struct {
	LC *local.Client
}

// Identify extracts the Tailscale caller identity from an HTTP request.
func (ti *TailscaleIdentifier) Identify(r *http.Request) (*Caller, error) {
	who, err := ti.LC.WhoIs(r.Context(), r.RemoteAddr)
	if err != nil {
		return nil, fmt.Errorf("WhoIs(%s): %w", r.RemoteAddr, err)
	}
	return callerFromWhoIs(who), nil
}

func callerFromWhoIs(who *apitype.WhoIsResponse) *Caller {
	c := &Caller{}

	if who.Node != nil {
		c.Node = who.Node.ComputedName
		c.NodeID = string(who.Node.StableID)
		if len(who.Node.Addresses) > 0 {
			c.TailscaleIP = who.Node.Addresses[0].Addr().String()
		}
		if len(who.Node.Tags) > 0 {
			c.Tags = who.Node.Tags
			c.IsTagged = true
		}
	}

	if who.UserProfile != nil && !c.IsTagged {
		c.UserLogin = string(who.UserProfile.LoginName)
		c.DisplayName = string(who.UserProfile.DisplayName)
	}

	c.Caps = who.CapMap

	return c
}

// WithCaller attaches a Caller to the request context.
func WithCaller(ctx context.Context, c *Caller) context.Context {
	return context.WithValue(ctx, contextKey{}, c)
}

// FromContext extracts a Caller from the request context.
func FromContext(ctx context.Context) *Caller {
	c, _ := ctx.Value(contextKey{}).(*Caller)
	return c
}

// DemoIdentifier always returns a fixed demo caller. Used with --demo flag.
type DemoIdentifier struct {
	Inner Identifier
}

func (d *DemoIdentifier) Identify(r *http.Request) (*Caller, error) {
	return &Caller{
		UserLogin:   "calvin@corp.dev",
		DisplayName: "Calvin Klaude",
		Node:        "calvins-macbook",
		TailscaleIP: "100.64.1.42",
	}, nil
}
