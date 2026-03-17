package audit

import (
	"testing"
	"time"
)

func TestLogAndQuery(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLogger(dir)
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	defer l.Close()

	l.Log(Entry{
		Caller:    "scott@github",
		CallerIP:  "100.64.0.1",
		Node:      "little-mac",
		Server:    "gitea",
		Method:    "tools/call",
		Tool:      "mcp__gitea__list_repos",
		LatencyMs: 42,
		Status:    "ok",
	})
	l.Log(Entry{
		Caller:    "owl",
		CallerIP:  "100.100.100.1",
		Node:      "owl",
		Tags:      "tag:ai-agent",
		Server:    "matrix",
		Method:    "tools/call",
		Tool:      "send_message",
		LatencyMs: 15,
		Status:    "ok",
	})

	// Query all
	rows, err := l.Query(QueryParams{})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	// Most recent first
	if rows[0].Tool != "send_message" {
		t.Errorf("first row tool = %q, want send_message", rows[0].Tool)
	}

	// Filter by caller
	rows, err = l.Query(QueryParams{Caller: "scott@github"})
	if err != nil {
		t.Fatalf("Query by caller: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows for scott, want 1", len(rows))
	}

	// Filter by server
	rows, err = l.Query(QueryParams{Server: "matrix"})
	if err != nil {
		t.Fatalf("Query by server: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows for matrix, want 1", len(rows))
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLogger(dir)
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	defer l.Close()

	l.Log(Entry{
		Caller: "test",
		Server: "test",
		Method: "test",
		Status: "ok",
	})

	// Prune with -1s (cutoff in the future) should remove everything
	n, err := l.Prune(-time.Second)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if n != 1 {
		t.Errorf("pruned %d rows, want 1", n)
	}

	// Add another and prune with 1 hour — should keep it
	l.Log(Entry{
		Caller: "test",
		Server: "test",
		Method: "test",
		Status: "ok",
	})
	n, err = l.Prune(time.Hour)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if n != 0 {
		t.Errorf("pruned %d rows, want 0", n)
	}
}

func TestLogWithRecordingAndGetRecording(t *testing.T) {
	l, err := NewLogger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	entry := Entry{
		Caller: "test@user", Server: "gitea", Method: "tools/call",
		Tool: "list_repos", LatencyMs: 10, Status: "ok",
	}
	reqBody := []byte(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"list_repos"}}`)
	respBody := []byte(`{"jsonrpc":"2.0","result":{"content":[{"text":"ok"}]}}`)

	id := l.LogWithRecording(entry, reqBody, respBody)
	if id == 0 {
		t.Fatal("LogWithRecording returned 0")
	}

	rec, err := l.GetRecording(id)
	if err != nil {
		t.Fatalf("GetRecording: %v", err)
	}
	if rec.AuditID != id {
		t.Errorf("AuditID = %d, want %d", rec.AuditID, id)
	}
	if rec.Request == "" {
		t.Error("Request should not be empty")
	}
	if rec.Response == "" {
		t.Error("Response should not be empty")
	}
	if rec.Row.Caller != "test@user" {
		t.Errorf("Row.Caller = %q", rec.Row.Caller)
	}
	if rec.Row.Tool != "list_repos" {
		t.Errorf("Row.Tool = %q", rec.Row.Tool)
	}
}

func TestGetRecordingNotFound(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	_, err := l.GetRecording(99999)
	if err == nil {
		t.Error("expected error for nonexistent recording")
	}
}

func TestHasRecording(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	id := l.LogWithRecording(
		Entry{Caller: "t", Server: "t", Method: "t", Status: "ok"},
		[]byte("req"), []byte("resp"),
	)

	if !l.HasRecording(id) {
		t.Error("should have recording")
	}
	if l.HasRecording(99999) {
		t.Error("should not have recording for nonexistent ID")
	}
}

func TestHourlyCounts(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	l.Log(Entry{Caller: "a", Server: "gitea", Method: "tools/call", Status: "ok"})
	l.Log(Entry{Caller: "b", Server: "gitea", Method: "tools/call", Status: "error", Error: "fail"})
	l.Log(Entry{Caller: "c", Server: "nomad", Method: "tools/call", Status: "ok"})

	counts, err := l.HourlyCounts(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) == 0 {
		t.Fatal("expected at least 1 hourly count")
	}
	// Should have 3 total, 1 error
	total, errors := 0, 0
	for _, c := range counts {
		total += c.Total
		errors += c.Errors
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
	}
	if errors != 1 {
		t.Errorf("errors = %d, want 1", errors)
	}
}

func TestServerStats(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	l.Log(Entry{Caller: "a", Server: "gitea", Method: "tools/call", Status: "ok", LatencyMs: 10})
	l.Log(Entry{Caller: "b", Server: "gitea", Method: "tools/call", Status: "ok", LatencyMs: 20})
	l.Log(Entry{Caller: "c", Server: "nomad", Method: "tools/call", Status: "error", Error: "x", LatencyMs: 100})

	stats, err := l.ServerStats(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(stats))
	}

	// gitea should be first (most requests)
	if stats[0].Server != "gitea" {
		t.Errorf("first server = %q, want gitea", stats[0].Server)
	}
	if stats[0].Total != 2 {
		t.Errorf("gitea total = %d, want 2", stats[0].Total)
	}
	if stats[0].AvgLatency != 15 {
		t.Errorf("gitea avg latency = %f, want 15", stats[0].AvgLatency)
	}
	if stats[1].Errors != 1 {
		t.Errorf("nomad errors = %d, want 1", stats[1].Errors)
	}
}

func TestTotalRequests(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	if n := l.TotalRequests(); n != 0 {
		t.Errorf("empty db: got %d, want 0", n)
	}
	l.Log(Entry{Caller: "a", Server: "s", Method: "m", Status: "ok"})
	l.Log(Entry{Caller: "b", Server: "s", Method: "m", Status: "ok"})
	if n := l.TotalRequests(); n != 2 {
		t.Errorf("after 2 logs: got %d, want 2", n)
	}
}

func TestCount(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	l.Log(Entry{Caller: "alice", Server: "gitea", Method: "tools/call", Status: "ok"})
	l.Log(Entry{Caller: "alice", Server: "gitea", Method: "tools/call", Status: "error", Error: "fail"})
	l.Log(Entry{Caller: "bob", Server: "nomad", Method: "tools/call", Status: "ok"})

	if n := l.Count(QueryParams{}); n != 3 {
		t.Errorf("all: got %d, want 3", n)
	}
	if n := l.Count(QueryParams{Server: "gitea"}); n != 2 {
		t.Errorf("gitea: got %d, want 2", n)
	}
	if n := l.Count(QueryParams{Status: "error"}); n != 1 {
		t.Errorf("errors: got %d, want 1", n)
	}
	if n := l.Count(QueryParams{Caller: "bob"}); n != 1 {
		t.Errorf("bob: got %d, want 1", n)
	}
}

func TestRecordingIDs(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	id1 := l.LogWithRecording(
		Entry{Caller: "a", Server: "s", Method: "m", Status: "ok"},
		[]byte("req"), []byte("resp"),
	)
	l.Log(Entry{Caller: "b", Server: "s", Method: "m", Status: "ok"}) // no recording

	ids := l.RecordingIDs([]int64{id1, id1 + 1, 99999})
	if !ids[id1] {
		t.Error("id1 should have recording")
	}
	if ids[id1+1] {
		t.Error("id2 should not have recording")
	}
	if ids[99999] {
		t.Error("nonexistent should not have recording")
	}

	// Empty input
	empty := l.RecordingIDs(nil)
	if empty != nil {
		t.Error("nil input should return nil")
	}
}

func TestHourlyBreakdown(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	l.Log(Entry{Caller: "alice", Server: "gitea", Method: "tools/call", Status: "ok"})
	l.Log(Entry{Caller: "alice", Server: "gitea", Method: "tools/call", Status: "ok"})
	l.Log(Entry{Caller: "bob", Server: "nomad", Method: "tools/call", Status: "ok"})

	details, err := l.HourlyBreakdown(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(details) < 2 {
		t.Fatalf("expected at least 2 breakdown entries, got %d", len(details))
	}

	// alice→gitea should have count 2
	found := false
	for _, d := range details {
		if d.Caller == "alice" && d.Server == "gitea" && d.Count == 2 {
			found = true
		}
	}
	if !found {
		t.Error("expected alice→gitea with count 2")
	}
}

func TestQueryWithStatusFilter(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	l.Log(Entry{Caller: "a", Server: "s", Method: "m", Status: "ok"})
	l.Log(Entry{Caller: "b", Server: "s", Method: "m", Status: "error", Error: "fail"})
	l.Log(Entry{Caller: "c", Server: "s", Method: "m", Status: "denied"})

	rows, _ := l.Query(QueryParams{Status: "ok"})
	if len(rows) != 1 {
		t.Errorf("status=ok: got %d, want 1", len(rows))
	}
	rows, _ = l.Query(QueryParams{Status: "error"})
	if len(rows) != 1 {
		t.Errorf("status=error: got %d, want 1", len(rows))
	}
}

func TestQueryWithOffset(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	for i := 0; i < 5; i++ {
		l.Log(Entry{Caller: "a", Server: "s", Method: "m", Status: "ok"})
	}

	rows, _ := l.Query(QueryParams{Limit: 2, Offset: 0})
	if len(rows) != 2 {
		t.Errorf("page 1: got %d, want 2", len(rows))
	}
	rows, _ = l.Query(QueryParams{Limit: 2, Offset: 2})
	if len(rows) != 2 {
		t.Errorf("page 2: got %d, want 2", len(rows))
	}
	rows, _ = l.Query(QueryParams{Limit: 2, Offset: 4})
	if len(rows) != 1 {
		t.Errorf("page 3: got %d, want 1", len(rows))
	}
}

func TestRecordingTruncation(t *testing.T) {
	l, _ := NewLogger(t.TempDir())
	defer l.Close()

	// Create a body larger than maxRecordingSize
	bigBody := make([]byte, maxRecordingSize+1000)
	for i := range bigBody {
		bigBody[i] = 'x'
	}

	id := l.LogWithRecording(
		Entry{Caller: "t", Server: "t", Method: "t", Status: "ok"},
		bigBody, []byte("small"),
	)

	rec, err := l.GetRecording(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Request) > maxRecordingSize {
		t.Errorf("request should be truncated to %d, got %d", maxRecordingSize, len(rec.Request))
	}
}
