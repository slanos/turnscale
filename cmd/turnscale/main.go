package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tailscale.com/tsnet"

	"github.com/slanos/turnscale/internal/audit"
	"github.com/slanos/turnscale/internal/config"
	"github.com/slanos/turnscale/internal/gateway"
	"github.com/slanos/turnscale/internal/identity"
	"github.com/slanos/turnscale/internal/policy"
)

func main() {
	configPath := flag.String("config", "gateway.yaml", "path to gateway config file")
	demo := flag.Bool("demo", false, "seed database with demo data for showcase")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	slog.Info("config loaded", "hostname", cfg.Hostname, "servers", len(cfg.Servers), "policies", len(cfg.Policies))

	// Initialize audit logger
	auditor, err := audit.NewLogger(cfg.StateDir)
	if err != nil {
		slog.Error("failed to initialize audit logger", "error", err)
		os.Exit(1)
	}
	defer auditor.Close()

	if *demo {
		seedDemoData(auditor)
	}

	// Start daily pruning
	go pruneLoop(auditor)

	// Set up tsnet
	ts := &tsnet.Server{
		Hostname: cfg.Hostname,
		Dir:      cfg.StateDir,
		Logf:     func(format string, args ...any) { slog.Debug(fmt.Sprintf(format, args...)) },
	}
	if key := os.Getenv("TS_AUTHKEY"); key != "" {
		ts.AuthKey = key
	}
	defer ts.Close()

	slog.Info("starting tsnet", "hostname", cfg.Hostname)
	ln, err := ts.ListenTLS("tcp", ":443")
	if err != nil {
		slog.Error("tsnet listen failed", "error", err)
		os.Exit(1)
	}
	defer ln.Close()

	lc, err := ts.LocalClient()
	if err != nil {
		slog.Error("tsnet local client failed", "error", err)
		os.Exit(1)
	}

	var ident identity.Identifier = &identity.TailscaleIdentifier{LC: lc}
	if *demo {
		ident = &identity.DemoIdentifier{Inner: ident}
	}
	pol := policy.NewEngine(cfg.Policies)
	gw := gateway.New(cfg, ident, pol, auditor)

	server := &http.Server{Handler: gw.Handler()}

	// HTTP→HTTPS redirect on :80
	httpLn, err := ts.Listen("tcp", ":80")
	if err != nil {
		slog.Warn("could not listen on :80 for redirect", "error", err)
	} else {
		go func() {
			redirect := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				target := "https://" + r.Host + r.URL.RequestURI()
				http.Redirect(w, r, target, http.StatusMovedPermanently)
			})}
			redirect.Serve(httpLn)
		}()
	}

	// Graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("gateway listening", "addr", ln.Addr().String())
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.Shutdown(shutdownCtx)
}

func pruneLoop(auditor *audit.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		n, err := auditor.Prune(30 * 24 * time.Hour)
		if err != nil {
			slog.Error("audit prune failed", "error", err)
		} else if n > 0 {
			slog.Info("pruned audit entries", "count", n)
		}
	}
}

func seedDemoData(auditor *audit.Logger) {
	callers := []struct {
		name string
		ip   string
		node string
		tags string
	}{
		{"alice@corp.dev", "100.64.1.10", "alice-laptop", ""},
		{"bob@corp.dev", "100.64.1.20", "bob-desktop", ""},
		{"claude-agent (tag:ai-agent)", "100.64.2.1", "claude-agent", "tag:ai-agent"},
		{"deploy-bot (tag:ai-agent)", "100.64.2.2", "deploy-bot", "tag:ai-agent"},
	}

	servers := []string{"gitea", "nomad", "matrix", "letta", "omada"}

	tools := map[string][]string{
		"gitea":  {"list_repos", "create_issue", "get_file_content", "create_pull_request", "merge_pull_request", "list_branches", "search_repos", "get_my_user_info", "edit_issue"},
		"nomad":  {"list_jobs", "get_job", "get_allocation_logs", "list_nodes", "get_cluster_leader", "stop_job", "run_job"},
		"matrix": {"list_rooms", "send_message", "read_messages", "search_messages", "get_room_info"},
		"letta":  {"list_agents", "prompt_agent", "read_memory_block", "create_agent", "list_memory_blocks"},
		"omada":  {"listDevices", "listClients", "getSwitchPorts", "getInternetInfo", "listEvents"},
	}

	methods := []string{"tools/call", "tools/call", "tools/call", "tools/list", "initialize"}
	statuses := []string{"ok", "ok", "ok", "ok", "ok", "ok", "ok", "ok", "error", "denied"}

	now := time.Now().UTC()
	total := 0

	for h := 23; h >= 0; h-- {
		// More activity during work hours, taper off at night
		count := 5 + rand.Intn(15)
		if h >= 9 && h <= 17 {
			count = 20 + rand.Intn(40)
		} else if h >= 1 && h <= 5 {
			count = 1 + rand.Intn(4)
		}

		for i := 0; i < count; i++ {
			c := callers[rand.Intn(len(callers))]
			srv := servers[rand.Intn(len(servers))]
			method := methods[rand.Intn(len(methods))]
			status := statuses[rand.Intn(len(statuses))]
			tool := ""
			if method == "tools/call" {
				srvTools := tools[srv]
				tool = srvTools[rand.Intn(len(srvTools))]
			}
			latency := int64(5 + rand.Intn(200))
			errMsg := ""
			if status == "error" {
				errMsg = "backend timeout after " + fmt.Sprintf("%dms", latency)
			}

			hourStart := now.Add(-time.Duration(h) * time.Hour).Truncate(time.Hour)
			ts := hourStart.Add(time.Duration(rand.Intn(3600)) * time.Second)

			entry := audit.Entry{
				Caller:    c.name,
				CallerIP:  c.ip,
				Node:      c.node,
				Tags:      c.tags,
				Server:    srv,
				Method:    method,
				Tool:      tool,
				LatencyMs: latency,
				Status:    status,
				Error:     errMsg,
			}

			// Some entries get session recordings
			if c.tags != "" && method == "tools/call" && rand.Intn(3) == 0 {
				req := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"%s"}}`, tool)
				resp := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"ok: %s completed in %dms"}]}}`, tool, latency)
				auditor.LogWithRecording(entry, []byte(req), []byte(resp))
			} else {
				auditor.Log(entry)
			}

			// Backdate the timestamp
			auditor.BackdateLastEntry(ts)
			total++
		}
	}

	slog.Info("demo data seeded", "entries", total)
}
