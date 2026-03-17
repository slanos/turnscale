package identity

import (
	"context"
	"net/netip"
	"testing"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/tailcfg"
)

func TestCallerStringUser(t *testing.T) {
	c := &Caller{UserLogin: "scott@github", Node: "little-mac"}
	if s := c.String(); s != "scott@github@little-mac" {
		t.Errorf("String() = %q, want scott@github@little-mac", s)
	}
}

func TestCallerStringTagged(t *testing.T) {
	c := &Caller{Node: "owl", Tags: []string{"tag:ai-agent"}, IsTagged: true}
	if s := c.String(); s != "owl (tag:ai-agent)" {
		t.Errorf("String() = %q, want owl (tag:ai-agent)", s)
	}
}

func TestCallerFromWhoIsUser(t *testing.T) {
	who := &apitype.WhoIsResponse{
		Node: &tailcfg.Node{
			ComputedName: "little-mac",
			StableID:     "stable123",
			Addresses:    []netip.Prefix{netip.MustParsePrefix("100.64.0.1/32")},
		},
		UserProfile: &tailcfg.UserProfile{
			LoginName:   "scott@github",
			DisplayName: "Scott",
		},
	}

	c := callerFromWhoIs(who)

	if c.UserLogin != "scott@github" {
		t.Errorf("UserLogin = %q", c.UserLogin)
	}
	if c.DisplayName != "Scott" {
		t.Errorf("DisplayName = %q", c.DisplayName)
	}
	if c.Node != "little-mac" {
		t.Errorf("Node = %q", c.Node)
	}
	if c.NodeID != "stable123" {
		t.Errorf("NodeID = %q", c.NodeID)
	}
	if c.TailscaleIP != "100.64.0.1" {
		t.Errorf("TailscaleIP = %q", c.TailscaleIP)
	}
	if c.IsTagged {
		t.Error("expected IsTagged=false for user node")
	}
}

func TestCallerFromWhoIsTagged(t *testing.T) {
	who := &apitype.WhoIsResponse{
		Node: &tailcfg.Node{
			ComputedName: "owl",
			StableID:     "stable456",
			Tags:         []string{"tag:ai-agent"},
			Addresses:    []netip.Prefix{netip.MustParsePrefix("100.64.0.2/32")},
		},
		UserProfile: &tailcfg.UserProfile{
			LoginName: "should-be-ignored",
		},
	}

	c := callerFromWhoIs(who)

	if !c.IsTagged {
		t.Error("expected IsTagged=true")
	}
	if c.UserLogin != "" {
		t.Errorf("tagged node should not have UserLogin, got %q", c.UserLogin)
	}
	if len(c.Tags) != 1 || c.Tags[0] != "tag:ai-agent" {
		t.Errorf("Tags = %v", c.Tags)
	}
}

func TestCallerFromWhoIsWithCapMap(t *testing.T) {
	caps := tailcfg.PeerCapMap{
		"example.com/cap/test": {tailcfg.RawMessage(`{"foo":"bar"}`)},
	}
	who := &apitype.WhoIsResponse{
		Node: &tailcfg.Node{
			ComputedName: "test",
			Addresses:    []netip.Prefix{netip.MustParsePrefix("100.64.0.3/32")},
		},
		UserProfile: &tailcfg.UserProfile{LoginName: "test@user"},
		CapMap:      caps,
	}

	c := callerFromWhoIs(who)

	if c.Caps == nil {
		t.Fatal("Caps should not be nil")
	}
	if _, ok := c.Caps["example.com/cap/test"]; !ok {
		t.Error("missing capability in CapMap")
	}
}

func TestCallerFromWhoIsNilNode(t *testing.T) {
	who := &apitype.WhoIsResponse{}
	c := callerFromWhoIs(who)
	if c.Node != "" || c.TailscaleIP != "" {
		t.Error("nil node should result in empty fields")
	}
}

func TestWithCallerAndFromContext(t *testing.T) {
	c := &Caller{UserLogin: "test@user", Node: "test-node"}
	ctx := WithCaller(context.Background(), c)

	got := FromContext(ctx)
	if got == nil {
		t.Fatal("FromContext returned nil")
	}
	if got.UserLogin != "test@user" {
		t.Errorf("UserLogin = %q", got.UserLogin)
	}
}

func TestFromContextEmpty(t *testing.T) {
	got := FromContext(context.Background())
	if got != nil {
		t.Error("expected nil from empty context")
	}
}
