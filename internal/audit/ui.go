package audit

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
)

var auditTemplate = template.Must(template.New("audit").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<link rel="icon" href="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'><circle cx='16' cy='16' r='14' fill='%239ece6a'/></svg>">
<title>Turnscale — Audit Log</title>
<style>
  :root {
    --bg: #131315; --bg-raised: #1c1c1f; --bg-hover: #202024;
    --text: #d4d4d8; --text-dim: #a1a1a8; --text-muted: #7e7e88;
    --border: #27272a; --border-hover: #3f3f46;
    --accent: #7aa2f7; --ok: #9ece6a; --err: #f7768e; --warn: #e0af68;
  }
  * { margin: 0; padding: 0; box-sizing: border-box; }
  body {
    font-family: -apple-system, system-ui, sans-serif;
    background: var(--bg); color: var(--text); line-height: 1.5; font-size: 14px;
  }
  a { color: var(--accent); text-decoration: none; }
  a:hover { text-decoration: underline; }
  .wrap { max-width: 1000px; margin: 0 auto; padding: 24px; }
  .hdr {
    display: flex; justify-content: space-between; align-items: baseline;
    margin-bottom: 24px; padding-bottom: 16px; border-bottom: 1px solid var(--border);
  }
  .hdr h1 { font-size: 16px; font-weight: 600; color: var(--text); }
  .hdr h1 span { font-weight: 400; color: var(--text-muted); }
  .hdr nav { display: flex; gap: 16px; font-size: 13px; }
  .hdr nav a { color: var(--text-muted); }
  .hdr nav a.on { color: var(--text); }

  .filters {
    display: flex; gap: 8px; margin-bottom: 16px; flex-wrap: wrap; align-items: center;
  }
  .filters input, .filters select {
    font-family: inherit; font-size: 13px; padding: 6px 10px;
    background: var(--bg-raised); color: var(--text); border: 1px solid var(--border-hover); border-radius: 4px;
  }
  .filters input:focus, .filters select:focus { outline: none; border-color: var(--accent); }
  .filters button {
    font-family: inherit; font-size: 13px; padding: 6px 14px;
    background: var(--bg-hover); color: var(--text); border: 1px solid var(--border-hover); border-radius: 4px; cursor: pointer;
  }
  .filters button:hover { background: var(--bg-raised); border-color: var(--text-muted); }

  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th {
    text-align: left; padding: 6px 8px; color: var(--text-muted); font-weight: 600;
    font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em;
    border-bottom: 1px solid var(--border); position: sticky; top: 0; background: var(--bg);
  }
  td { padding: 5px 8px; border-bottom: 1px solid var(--bg-raised); color: var(--text-dim); }
  tbody tr { cursor: pointer; }
  tbody tr:hover td { color: var(--text); background: var(--bg-hover); }
  td.ts { color: var(--text-muted); white-space: nowrap; font-size: 11px; }
  td.mono { font-family: ui-monospace, monospace; font-size: 11px; }
  .s-ok { color: var(--ok); }
  .s-error { color: var(--err); }
  .s-denied { color: var(--warn); }
  .empty { text-align: center; padding: 24px 8px; color: var(--text-muted); }
  .err-cell { max-width: 200px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--err); font-size: 11px; }

  .pager {
    display: flex; gap: 8px; align-items: center; margin-top: 16px; font-size: 13px; color: var(--text-muted);
  }
  .pager a {
    padding: 4px 10px; border: 1px solid var(--border-hover); border-radius: 4px; color: var(--text-dim);
    text-decoration: none;
  }
  .pager a:hover { background: var(--bg-hover); color: var(--text); }
  .pager a.disabled { pointer-events: none; opacity: 0.3; }
  .pager .current { color: var(--text); }

  .modal-bg {
    display: none; position: fixed; inset: 0; background: rgba(0,0,0,0.7);
    z-index: 100; justify-content: center; align-items: center;
  }
  .modal-bg.open { display: flex; }
  .modal {
    background: var(--bg-raised); border: 1px solid var(--border-hover); border-radius: 6px;
    max-width: 700px; width: 90%; max-height: 80vh; overflow-y: auto; padding: 20px;
  }
  .modal-title { font-size: 14px; font-weight: 600; color: var(--text); margin-bottom: 12px; display: flex; justify-content: space-between; }
  .modal-close { background: none; border: none; color: var(--text-muted); font-size: 18px; cursor: pointer; padding: 0 4px; }
  .modal-close:hover { color: var(--text); }
  .modal-row { display: flex; gap: 8px; padding: 4px 0; font-size: 12px; border-bottom: 1px solid var(--border); }
  .modal-row:last-child { border-bottom: none; }
  .modal-lbl { color: var(--text-muted); min-width: 80px; font-weight: 500; text-transform: uppercase; font-size: 10px; letter-spacing: 0.04em; padding-top: 2px; flex-shrink: 0; }
  .modal-val { color: var(--text); word-break: break-all; }
  .modal-val.mono { font-family: ui-monospace, monospace; font-size: 11px; }
  .modal-err {
    background: #1a1111; border: 1px solid #332222; border-radius: 4px;
    padding: 8px 10px; font-family: ui-monospace, monospace; font-size: 11px;
    color: var(--err); white-space: pre-wrap; word-break: break-all; max-height: 200px;
    overflow-y: auto;
  }

  footer { margin-top: 48px; font-size: 11px; color: var(--text-muted); text-align: center; }
</style>
</head>
<body>
<div class="wrap">
  <div class="hdr">
    <h1>Turnscale <span>/ audit</span></h1>
    <nav>
      <a href="/ui/">dashboard</a>
      <a href="/ui/audit" class="on">audit</a>
    </nav>
  </div>

  <form class="filters" method="GET" action="/ui/audit">
    <input name="caller" placeholder="caller" value="{{.Params.Caller}}" style="width:140px">
    <input name="server" placeholder="server" value="{{.Params.Server}}" style="width:100px">
    <input name="tool" placeholder="tool" value="{{.Params.Tool}}" style="width:120px">
    <select name="status">
      <option value="">all status</option>
      <option value="ok"{{if eq .Params.Status "ok"}} selected{{end}}>ok</option>
      <option value="error"{{if eq .Params.Status "error"}} selected{{end}}>error</option>
      <option value="denied"{{if eq .Params.Status "denied"}} selected{{end}}>denied</option>
    </select>
    <input name="limit" value="{{.Params.Limit}}" type="number" min="1" max="500" style="width:60px" placeholder="50">
    <input type="hidden" name="page" value="1">
    <button type="submit">filter</button>
    {{if or .Params.Caller .Params.Server .Params.Tool .Params.Status}}<a href="/ui/audit" style="font-size:12px;color:var(--text-muted)">clear</a>{{end}}
    <a href="/ui/audit?{{.QueryString}}&format=json" style="font-size:12px;color:#555;margin-left:auto">export json</a>
  </form>

  <table>
    <thead>
      <tr>
        <th>Time</th>
        <th>Caller</th>
        <th>Server</th>
        <th>Method</th>
        <th>Tool</th>
        <th>ms</th>
        <th>Status</th>
        <th>Error</th>
      </tr>
    </thead>
    <tbody>
      {{if not .Rows}}<tr><td colspan="8" class="empty">No audit entries found.</td></tr>{{end}}
      {{range .Rows}}
      <tr onclick="showModal(this)" data-ts="{{.Timestamp}}" data-caller="{{.Caller}}" data-ip="{{.CallerIP}}" data-node="{{.Node}}" data-tags="{{.Tags}}" data-server="{{.Server}}" data-method="{{.Method}}" data-tool="{{.Tool}}" data-latency="{{.LatencyMs}}" data-status="{{.Status}}" data-error="{{.Error}}" data-id="{{.ID}}">
        <td class="ts">{{.Timestamp}}</td>
        <td>{{.Caller}}</td>
        <td>{{.Server}}</td>
        <td>{{.Method}}</td>
        <td class="mono">{{.Tool}}</td>
        <td>{{.LatencyMs}}</td>
        <td class="s-{{.Status}}">{{.Status}}</td>
        <td class="err-cell">{{.Error}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>

  {{if gt .TotalPages 1}}
  <div class="pager">
    <a href="/ui/audit?{{.QueryString}}&page={{.PrevPage}}" class="{{if le .Page 1}}disabled{{end}}">&larr; prev</a>
    <span class="current">page {{.Page}} of {{.TotalPages}}</span>
    <a href="/ui/audit?{{.QueryString}}&page={{.NextPage}}" class="{{if ge .Page .TotalPages}}disabled{{end}}">next &rarr;</a>
    <span style="color:var(--text-muted)">({{.Total}} total)</span>
  </div>
  {{else if .Total}}
  <div class="pager"><span style="color:var(--text-muted)">{{.Total}} entries</span></div>
  {{end}}

  <footer>Full audit log &middot; filterable by caller, server, tool, status</footer>
</div>
<div class="modal-bg" id="modal" onclick="if(event.target===this)this.classList.remove('open')">
  <div class="modal">
    <div class="modal-title">
      <span id="modal-title">Request Detail</span>
      <button class="modal-close" onclick="document.getElementById('modal').classList.remove('open')">&times;</button>
    </div>
    <div id="modal-body"></div>
  </div>
</div>
<script>
function esc(s){return s?s.replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;'):''}
function showModal(tr) {
  var d = tr.dataset;
  var rows = [
    ['Time', esc(d.ts)],
    ['Caller', esc(d.caller)],
    ['Node', esc(d.node)],
    ['IP', esc(d.ip)],
    ['Server', esc(d.server)],
    ['Method', esc(d.method)],
  ];
  if (d.tool) rows.push(['Tool', esc(d.tool)]);
  rows.push(['Latency', esc(d.latency) + 'ms']);
  rows.push(['Status', '<span class="s-' + esc(d.status) + '">' + esc(d.status) + '</span>']);
  if (d.tags) rows.push(['Tags', esc(d.tags)]);
  var html = '';
  for (var i = 0; i < rows.length; i++) {
    var cls = (rows[i][0] === 'Tool') ? ' mono' : '';
    html += '<div class="modal-row"><span class="modal-lbl">' + rows[i][0] + '</span><span class="modal-val' + cls + '">' + rows[i][1] + '</span></div>';
  }
  if (d.error) {
    html += '<div class="modal-row"><span class="modal-lbl">Error</span><div class="modal-err">' + esc(d.error) + '</div></div>';
  }
  document.getElementById('modal-title').textContent = d.method + (d.tool ? ' / ' + d.tool : '') + ' \u2192 ' + d.server;
  document.getElementById('modal-body').innerHTML = html;
  document.getElementById('modal').classList.add('open');
}
document.addEventListener('keydown', function(e) {
  if (e.key === 'Escape') document.getElementById('modal').classList.remove('open');
});
</script>
</body>
</html>
`))

// UIHandler returns an HTTP handler that renders the audit log web UI.
func UIHandler(logger *Logger) http.HandlerFunc {
	type pageData struct {
		Params      QueryParams
		Rows        []Row
		Page        int
		TotalPages  int
		Total       int
		PrevPage    int
		NextPage    int
		QueryString string
	}
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 {
			limit = 50
		}
		page, _ := strconv.Atoi(q.Get("page"))
		if page <= 0 {
			page = 1
		}

		params := QueryParams{
			Caller: q.Get("caller"),
			Server: q.Get("server"),
			Tool:   q.Get("tool"),
			Status: q.Get("status"),
			Since:  q.Get("since"),
			Limit:  limit,
			Offset: (page - 1) * limit,
		}

		total := logger.Count(params)
		totalPages := (total + limit - 1) / limit
		if totalPages < 1 {
			totalPages = 1
		}

		rows, err := logger.Query(params)
		if err != nil {
			http.Error(w, "query error: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// JSON export
		if q.Get("format") == "json" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Disposition", "attachment; filename=audit.json")
			json.NewEncoder(w).Encode(rows)
			return
		}

		// Build query string for pagination links (without page)
		qs := ""
		if params.Caller != "" {
			qs += "caller=" + url.QueryEscape(params.Caller) + "&"
		}
		if params.Server != "" {
			qs += "server=" + url.QueryEscape(params.Server) + "&"
		}
		if params.Tool != "" {
			qs += "tool=" + url.QueryEscape(params.Tool) + "&"
		}
		if params.Status != "" {
			qs += "status=" + url.QueryEscape(params.Status) + "&"
		}
		qs += fmt.Sprintf("limit=%d", limit)

		prev := page - 1
		if prev < 1 {
			prev = 1
		}
		next := page + 1
		if next > totalPages {
			next = totalPages
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		auditTemplate.Execute(w, pageData{
			Params:      params,
			Rows:        rows,
			Page:        page,
			TotalPages:  totalPages,
			Total:       total,
			PrevPage:    prev,
			NextPage:    next,
			QueryString: qs,
		})
	}
}
