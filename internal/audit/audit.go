package audit

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS audit_log (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	ts         TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
	caller     TEXT    NOT NULL,
	caller_ip  TEXT    NOT NULL DEFAULT '',
	node       TEXT    NOT NULL DEFAULT '',
	tags       TEXT    NOT NULL DEFAULT '',
	server     TEXT    NOT NULL,
	method     TEXT    NOT NULL,
	tool       TEXT    NOT NULL DEFAULT '',
	latency_ms INTEGER NOT NULL DEFAULT 0,
	status     TEXT    NOT NULL DEFAULT 'ok',
	error_msg  TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS session_recordings (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	audit_id   INTEGER NOT NULL,
	request    TEXT    NOT NULL DEFAULT '',
	response   TEXT    NOT NULL DEFAULT '',
	UNIQUE(audit_id)
);

CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_log(ts);
CREATE INDEX IF NOT EXISTS idx_audit_caller ON audit_log(caller);
CREATE INDEX IF NOT EXISTS idx_audit_server ON audit_log(server);
`

const maxRecordingSize = 64 * 1024 // 64KB cap per body

// Entry represents a single audit log entry.
type Entry struct {
	Caller    string
	CallerIP  string
	Node      string
	Tags      string
	Server    string
	Method    string
	Tool      string
	LatencyMs int64
	Status    string
	Error     string
}

// Row represents a stored audit log row (Entry + ID and timestamp).
type Row struct {
	ID        int64
	Timestamp string
	Entry
}

// Logger writes audit entries to SQLite.
type Logger struct {
	db *sql.DB
}

// NewLogger opens or creates a SQLite database at the given directory.
func NewLogger(stateDir string) (*Logger, error) {
	dbPath := filepath.Join(stateDir, "audit.db")

	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return nil, fmt.Errorf("creating state dir: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening audit db: %w", err)
	}

	// SQLite only supports one concurrent writer. Capping the pool to a single
	// connection eliminates SQLITE_BUSY contention between goroutines while WAL
	// mode still allows concurrent readers alongside that one writer.
	db.SetMaxOpenConns(1)

	// modernc.org/sqlite ignores DSN query params like ?_journal_mode=WAL —
	// apply pragmas explicitly after open instead.
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("setting pragma %q: %w", pragma, err)
		}
	}

	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("creating audit schema: %w", err)
	}

	return &Logger{db: db}, nil
}

// Log writes an audit entry to the database.
func (l *Logger) Log(e Entry) {
	_, err := l.db.Exec(
		`INSERT INTO audit_log (caller, caller_ip, node, tags, server, method, tool, latency_ms, status, error_msg)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Caller, e.CallerIP, e.Node, e.Tags, e.Server, e.Method, e.Tool, e.LatencyMs, e.Status, e.Error,
	)
	if err != nil {
		slog.Error("audit log write failed", "error", err)
	}
}

// QueryParams defines filters for querying audit logs.
type QueryParams struct {
	Caller string
	Server string
	Tool   string
	Status string // ok, error, denied, or empty for all
	Since  string // RFC3339 timestamp
	Limit  int
	Offset int
}

// Query retrieves audit log entries matching the given filters.
func (l *Logger) Query(p QueryParams) ([]Row, error) {
	if p.Limit <= 0 {
		p.Limit = 100
	}

	query := `SELECT id, ts, caller, caller_ip, node, tags, server, method, tool, latency_ms, status, error_msg
		FROM audit_log WHERE 1=1`
	args := []any{}

	if p.Caller != "" {
		query += " AND caller LIKE ?"
		args = append(args, "%"+p.Caller+"%")
	}
	if p.Server != "" {
		query += " AND server = ?"
		args = append(args, p.Server)
	}
	if p.Status != "" {
		query += " AND status = ?"
		args = append(args, p.Status)
	}
	if p.Tool != "" {
		query += " AND tool LIKE ?"
		args = append(args, "%"+p.Tool+"%")
	}
	if p.Since != "" {
		query += " AND ts >= ?"
		args = append(args, p.Since)
	}

	query += " ORDER BY id DESC LIMIT ? OFFSET ?"
	args = append(args, p.Limit, p.Offset)

	rows, err := l.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(
			&r.ID, &r.Timestamp, &r.Caller, &r.CallerIP, &r.Node, &r.Tags,
			&r.Server, &r.Method, &r.Tool, &r.LatencyMs, &r.Status, &r.Error,
		); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}

// Prune removes entries older than the given duration, including orphaned session recordings.
func (l *Logger) Prune(maxAge time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-maxAge).Format("2006-01-02T15:04:05.000Z")
	// Delete orphaned session recordings first
	l.db.Exec("DELETE FROM session_recordings WHERE audit_id IN (SELECT id FROM audit_log WHERE ts < ?)", cutoff)
	res, err := l.db.Exec("DELETE FROM audit_log WHERE ts < ?", cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// BackdateLastEntry updates the timestamp of the most recent audit entry (for demo data seeding).
func (l *Logger) BackdateLastEntry(t time.Time) {
	l.db.Exec("UPDATE audit_log SET ts = ? WHERE id = (SELECT MAX(id) FROM audit_log)",
		t.Format("2006-01-02T15:04:05.000Z"))
}

// TotalRequests returns the total number of audit entries.
func (l *Logger) TotalRequests() int {
	var count int
	l.db.QueryRow("SELECT COUNT(*) FROM audit_log").Scan(&count)
	return count
}

// Count returns the total number of entries matching the given filters.
func (l *Logger) Count(p QueryParams) int {
	query := "SELECT COUNT(*) FROM audit_log WHERE 1=1"
	args := []any{}
	if p.Caller != "" {
		query += " AND caller LIKE ?"
		args = append(args, "%"+p.Caller+"%")
	}
	if p.Server != "" {
		query += " AND server = ?"
		args = append(args, p.Server)
	}
	if p.Status != "" {
		query += " AND status = ?"
		args = append(args, p.Status)
	}
	if p.Tool != "" {
		query += " AND tool LIKE ?"
		args = append(args, "%"+p.Tool+"%")
	}
	if p.Since != "" {
		query += " AND ts >= ?"
		args = append(args, p.Since)
	}
	var count int
	l.db.QueryRow(query, args...).Scan(&count)
	return count
}

// LogWithRecording writes an audit entry and stores the request/response bodies.
// Returns the audit log ID.
func (l *Logger) LogWithRecording(e Entry, reqBody, respBody []byte) int64 {
	res, err := l.db.Exec(
		`INSERT INTO audit_log (caller, caller_ip, node, tags, server, method, tool, latency_ms, status, error_msg)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Caller, e.CallerIP, e.Node, e.Tags, e.Server, e.Method, e.Tool, e.LatencyMs, e.Status, e.Error,
	)
	if err != nil {
		slog.Error("audit log write failed", "error", err)
		return 0
	}
	id, _ := res.LastInsertId()

	// Store recording (truncate if too large)
	req := truncate(reqBody, maxRecordingSize)
	resp := truncate(respBody, maxRecordingSize)
	_, err = l.db.Exec(
		`INSERT INTO session_recordings (audit_id, request, response) VALUES (?, ?, ?)`,
		id, string(req), string(resp),
	)
	if err != nil {
		slog.Error("session recording write failed", "error", err)
	}
	return id
}

// Recording holds a session recording for one audit entry.
type Recording struct {
	AuditID  int64
	Request  string
	Response string
	Row      Row // the associated audit entry
}

// GetRecording retrieves the session recording for an audit entry.
func (l *Logger) GetRecording(auditID int64) (*Recording, error) {
	var rec Recording
	rec.AuditID = auditID
	err := l.db.QueryRow(
		`SELECT sr.request, sr.response,
			al.id, al.ts, al.caller, al.caller_ip, al.node, al.tags,
			al.server, al.method, al.tool, al.latency_ms, al.status, al.error_msg
		 FROM session_recordings sr
		 JOIN audit_log al ON al.id = sr.audit_id
		 WHERE sr.audit_id = ?`, auditID,
	).Scan(
		&rec.Request, &rec.Response,
		&rec.Row.ID, &rec.Row.Timestamp, &rec.Row.Caller, &rec.Row.CallerIP,
		&rec.Row.Node, &rec.Row.Tags, &rec.Row.Server, &rec.Row.Method,
		&rec.Row.Tool, &rec.Row.LatencyMs, &rec.Row.Status, &rec.Row.Error,
	)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// HasRecording checks if an audit entry has a session recording.
func (l *Logger) HasRecording(auditID int64) bool {
	var count int
	l.db.QueryRow("SELECT COUNT(*) FROM session_recordings WHERE audit_id = ?", auditID).Scan(&count)
	return count > 0
}

func truncate(b []byte, max int) []byte {
	if len(b) > max {
		return b[:max]
	}
	return b
}

// HourlyCount represents request volume for one hour.
type HourlyCount struct {
	Hour   string
	Total  int
	Errors int
	Denied int
}

// HourlyCounts returns request counts per hour for the last N hours.
func (l *Logger) HourlyCounts(hours int) ([]HourlyCount, error) {
	cutoff := time.Now().UTC().Add(-time.Duration(hours) * time.Hour).Format("2006-01-02T15:04:05.000Z")
	rows, err := l.db.Query(`
		SELECT strftime('%Y-%m-%dT%H:00:00Z', ts) as hour,
			COUNT(*) as total,
			SUM(CASE WHEN status = 'error' THEN 1 ELSE 0 END) as errors,
			SUM(CASE WHEN status = 'denied' THEN 1 ELSE 0 END) as denied
		FROM audit_log WHERE ts >= ?
		GROUP BY hour ORDER BY hour`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []HourlyCount
	for rows.Next() {
		var h HourlyCount
		if err := rows.Scan(&h.Hour, &h.Total, &h.Errors, &h.Denied); err != nil {
			return nil, err
		}
		result = append(result, h)
	}
	return result, rows.Err()
}

// RecordingIDs returns the set of audit IDs that have session recordings.
func (l *Logger) RecordingIDs(auditIDs []int64) map[int64]bool {
	if len(auditIDs) == 0 {
		return nil
	}
	result := make(map[int64]bool)
	// Build IN clause
	placeholders := make([]string, len(auditIDs))
	args := make([]any, len(auditIDs))
	for i, id := range auditIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := "SELECT audit_id FROM session_recordings WHERE audit_id IN (" + strings.Join(placeholders, ",") + ")"
	rows, err := l.db.Query(query, args...)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		result[id] = true
	}
	return result
}

// HourlyDetail holds a caller+server count for one hour.
type HourlyDetail struct {
	Hour   string
	Caller string
	Server string
	Count  int
}

// HourlyBreakdown returns per-caller, per-server counts for each hour in the last N hours.
func (l *Logger) HourlyBreakdown(hours int) ([]HourlyDetail, error) {
	cutoff := time.Now().UTC().Add(-time.Duration(hours) * time.Hour).Format("2006-01-02T15:04:05.000Z")
	rows, err := l.db.Query(`
		SELECT strftime('%Y-%m-%dT%H:00:00Z', ts) as hour,
			caller, server, COUNT(*) as cnt
		FROM audit_log WHERE ts >= ?
		GROUP BY hour, caller, server
		ORDER BY hour, cnt DESC`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []HourlyDetail
	for rows.Next() {
		var d HourlyDetail
		if err := rows.Scan(&d.Hour, &d.Caller, &d.Server, &d.Count); err != nil {
			return nil, err
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

// ServerStat holds aggregate stats for one server.
type ServerStat struct {
	Server     string
	Total      int
	Errors     int
	AvgLatency float64
	MaxLatency int64
}

// ServerStats returns aggregate stats per server for the last N hours.
func (l *Logger) ServerStats(hours int) ([]ServerStat, error) {
	cutoff := time.Now().UTC().Add(-time.Duration(hours) * time.Hour).Format("2006-01-02T15:04:05.000Z")
	rows, err := l.db.Query(`
		SELECT server,
			COUNT(*) as total,
			SUM(CASE WHEN status != 'ok' THEN 1 ELSE 0 END) as errors,
			ROUND(AVG(latency_ms), 1) as avg_latency,
			MAX(latency_ms) as max_latency
		FROM audit_log WHERE ts >= ?
		GROUP BY server ORDER BY total DESC`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []ServerStat
	for rows.Next() {
		var s ServerStat
		if err := rows.Scan(&s.Server, &s.Total, &s.Errors, &s.AvgLatency, &s.MaxLatency); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// Close closes the database connection.
func (l *Logger) Close() error {
	return l.db.Close()
}
