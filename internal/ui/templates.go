package ui

import (
	"html/template"
	"strings"
)

var funcMap = template.FuncMap{
	"initial": initial,
	"join":    strings.Join,
	"sub":    func(a, b int) int { return a - b },
	"inc":    func(i int) int { return i + 1 },
	"half":   func(n int) int { return n / 2 },
	"hasRec": func(recIDs map[int64]bool, id int64) bool { return recIDs[id] },
}

var dashboardTmpl = template.Must(template.New("dashboard").Funcs(funcMap).Parse(dashboardHTML))
var sessionTmpl = template.Must(template.New("session").Parse(sessionHTML))

const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<link rel="icon" href="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'><circle cx='16' cy='16' r='14' fill='%239ece6a'/></svg>">
<title>Turnscale</title>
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
  input, select {
    font-family: inherit; font-size: 13px; padding: 6px 10px;
    background: var(--bg-raised); color: var(--text); border: 1px solid var(--border); border-radius: 4px;
  }
  input:focus-visible, select:focus-visible {
    outline: 2px solid var(--accent); outline-offset: 1px;
  }
  button, .btn {
    font-family: inherit; font-size: 13px; padding: 6px 14px;
    background: var(--bg-raised); color: var(--text); border: 1px solid var(--border); border-radius: 4px;
    cursor: pointer;
  }
  button:hover, .btn:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  button:focus-visible, .btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .btn-danger { color: var(--err); border-color: #4a2020; }
  .btn-danger:hover { background: #2a1515; }
  @media (prefers-reduced-motion: reduce) {
    *, *::before, *::after { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }
  }

  /* Header */
  .hdr {
    display: flex; justify-content: space-between; align-items: baseline;
    margin-bottom: 24px; padding-bottom: 16px; border-bottom: 1px solid var(--border);
  }
  .hdr h1 { font-size: 16px; font-weight: 600; color: #f0f0f2; }
  .hdr h1 span { font-weight: 400; color: var(--text-muted); }
  .hdr nav { display: flex; gap: 16px; font-size: 13px; }
  .hdr nav a { color: var(--text-muted); }
  .hdr nav a:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 2px; }
  .hdr nav a.on { color: var(--text); }

  .who { font-size: 13px; color: var(--text-dim); margin-bottom: 32px; }
  .who strong { color: var(--text); font-weight: 500; }
  .who .admin { color: var(--accent); font-size: 11px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.05em; }
  .who .grants { color: var(--ok); font-size: 11px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.05em; }
  .who .tag { color: var(--warn); }

  .label {
    font-size: 11px; font-weight: 600; color: var(--text-muted); text-transform: uppercase;
    letter-spacing: 0.08em; margin-bottom: 12px;
  }

  /* Chart */
  .chart-wrap {
    display: flex; gap: 0; margin-bottom: 4px;
  }
  .chart-yaxis {
    display: flex; flex-direction: column; justify-content: space-between;
    align-items: flex-end; padding-right: 6px;
    font-size: 9px; color: var(--text-muted); height: 120px;
    min-width: 28px;
  }
  .chart {
    display: flex; align-items: flex-end; gap: 2px; height: 120px;
    flex: 1; min-width: 0;
  }
  .chart-bar {
    flex: 1; min-width: 0;
    position: relative; height: 100%;
    display: flex; flex-direction: column; justify-content: flex-end;
    cursor: default;
  }
  .chart-bar .ok-part {
    background: #9ece6a; border-radius: 2px 2px 0 0; opacity: 0.6;
  }
  .chart-bar .err-part { background: #f7768e; opacity: 0.8; }
  .chart-bar .deny-part { background: #e0af68; opacity: 0.8; }
  .chart-bar:hover .ok-part { opacity: 1; }
  .chart-bar:hover .err-part { opacity: 1; }
  .chart-bar:hover .deny-part { opacity: 1; }
  .chart-tip {
    display: none; position: absolute; bottom: calc(100% + 6px);
    left: 0; z-index: 10; white-space: nowrap;
    background: var(--bg-raised); border: 1px solid var(--border-hover); border-radius: 4px;
    padding: 4px 8px; font-size: 11px; color: var(--text); pointer-events: none;
    max-width: 320px;
  }
  .chart-tip .ct-h { color: #f0f0f2; font-weight: 600; }
  .chart-tip .ct-ok { color: var(--ok); }
  .chart-tip .ct-err { color: var(--err); }
  .chart-tip .ct-deny { color: #e0af68; }
  .chart-tip .ct-row {
    color: var(--text-dim); font-size: 10px; margin-top: 2px;
    overflow: hidden; text-overflow: ellipsis;
  }
  .chart-tip .ct-cnt { color: var(--ok); float: right; margin-left: 8px; }
  .chart-bar:hover .chart-tip { display: block; }
  /* Keep tooltip on screen for right-edge bars */
  .chart-bar:nth-last-child(-n+4) .chart-tip { left: auto; right: 0; }
  .chart-totals {
    display: flex; gap: 16px; font-size: 11px; color: var(--text-dim); margin-bottom: 6px;
  }
  .chart-totals .ct-val { font-weight: 600; }
  .chart-labels {
    display: flex; gap: 2px; font-size: 9px; color: var(--text-muted); margin-bottom: 24px;
    padding-left: 34px;
  }
  .chart-labels span { flex: 1; text-align: center; }

  /* Servers */
  .srv-tbl { width: 100%; border-collapse: collapse; font-size: 12px; table-layout: fixed; }
  .srv-tbl th {
    text-align: left; padding: 5px 6px; color: var(--text-muted); font-weight: 600;
    font-size: 10px; text-transform: uppercase; letter-spacing: 0.05em;
    border-bottom: 1px solid var(--border);
  }
  .srv-tbl td { padding: 4px 6px; border-bottom: 1px solid var(--border); color: var(--text-dim); vertical-align: middle; font-variant-numeric: tabular-nums; }
  .srv-tbl tr:hover td { color: var(--text); }
  .srv-tbl .sn { color: var(--text); font-weight: 500; }
  .srv-tbl .srv-down .sn { color: var(--err); }
  .srv-tbl .tools-cell {
    font-family: ui-monospace, monospace; font-size: 11px; color: var(--text-muted);
    max-width: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .srv-tbl .tools-cell .denied { text-decoration: line-through; color: var(--err); }
  .srv-tbl .srv-main { cursor: pointer; }
  .srv-tbl .srv-main:hover td { background: var(--bg-raised); }
  .srv-tbl .srv-main:focus-visible td { outline: 2px solid var(--accent); }
  .srv-expand td { border-bottom: none; padding: 0; }
  .srv-expand { overflow: hidden; }
  .srv-expand-inner > div { overflow: hidden; }
  .srv-expand-inner {
    display: grid; grid-template-rows: 0fr;
    transition: grid-template-rows 0.2s ease-out;
  }
  .srv-expand-inner.open { grid-template-rows: 1fr; }
  .srv-expand-inner > div { overflow: hidden; }
  .srv-tools-full {
    padding: 8px 6px; font-family: ui-monospace, monospace; font-size: 11px;
    color: var(--text-dim); line-height: 1.8; word-break: break-all;
  }
  .srv-tools-full .denied { text-decoration: line-through; color: var(--err); }
  .srv-dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; }
  .srv-dot.up { background: var(--ok); }
  .srv-dot.down { background: var(--err); }
  .ok { color: var(--ok); }
  .no { color: var(--err); }
  .dim { color: var(--text-muted); }
  .icon-btn {
    background: none; border: none; cursor: pointer; padding: 6px;
    color: var(--text-muted); font-size: 14px; line-height: 1; border-radius: 3px;
    min-width: 28px; min-height: 28px; display: inline-flex; align-items: center; justify-content: center;
  }
  .icon-btn:hover { color: var(--text); background: var(--bg-raised); }
  .icon-btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .icon-btn.danger:hover { color: var(--err); background: #1a1111; }
  .srv-acts { white-space: nowrap; text-align: right; }

  .tools-hidden { display: none; }

  .srv-err {
    font-size: 12px; color: #f7768e; padding-left: 18px; margin-top: 6px;
    background: #1a1111; border: 1px solid #332222; border-radius: 4px;
    padding: 8px 12px 8px 18px; font-family: ui-monospace, monospace; word-break: break-all;
  }
  .srv-url { font-size: 11px; color: var(--text-muted); padding-left: 18px; font-family: ui-monospace, monospace; }

  /* Server management */
  .srv-actions { padding-left: 18px; margin-top: 8px; display: flex; gap: 6px; }
  .edit-form {
    padding: 8px 0; margin-top: 6px; border-top: 1px solid var(--border);
  }
  .edit-form .row { display: flex; gap: 8px; align-items: center; margin-bottom: 8px; }
  .edit-form .row:last-child { margin-bottom: 0; }
  .edit-form label { font-size: 12px; color: var(--text-muted); min-width: 70px; }
  .edit-form input { flex: 1; }

  /* Add server */
  .add-srv { margin-top: 8px; }
  .add-srv summary {
    font-size: 13px; color: var(--text-muted); cursor: pointer; list-style: none;
  }
  .add-srv summary::-webkit-details-marker { display: none; }
  .add-srv summary::before { content: '+ '; color: #7aa2f7; }
  .add-srv .form-row { display: flex; gap: 8px; align-items: center; margin-top: 8px; }
  .add-srv input { width: 180px; }

  /* Policies */
  .pols { margin-top: 32px; }
  .pol { padding: 8px 0; font-size: 13px; }
  .pol-name { color: var(--text); font-weight: 500; }
  .pol.you .pol-name { color: var(--accent); }
  .pol .you-tag {
    font-size: 10px; font-weight: 600; text-transform: uppercase;
    color: var(--accent); letter-spacing: 0.04em; margin-left: 6px;
  }
  .pol-detail { color: var(--text-muted); font-size: 12px; padding-left: 24px; }
  .pol-detail code { font-family: ui-monospace, monospace; font-size: 11px; color: var(--text-dim); }

  /* Activity */
  .activity { margin-top: 32px; }
  table { width: 100%; border-collapse: collapse; font-size: 12px; }
  th {
    text-align: left; padding: 6px 8px; color: var(--text-muted); font-weight: 600;
    font-size: 11px; text-transform: uppercase; letter-spacing: 0.05em;
    border-bottom: 1px solid var(--border);
  }
  td { padding: 5px 8px; border-bottom: 1px solid var(--border); color: var(--text-dim); font-variant-numeric: tabular-nums; }
  tr:hover td { color: var(--text); }
  td.ts { color: var(--text-muted); white-space: nowrap; }
  td.mono { font-family: ui-monospace, monospace; font-size: 11px; }
  .s-ok { color: var(--ok); }
  .s-error { color: var(--err); }
  .s-denied { color: var(--warn); }
  .empty { padding: 24px 8px; color: var(--text-muted); }
  .activity tr { cursor: pointer; }
  .activity tr:hover td { background: var(--bg-raised); }

  /* Refresh indicator */
  .refresh-dot {
    width: 6px; height: 6px; border-radius: 50%; background: var(--ok);
    display: inline-block; margin-left: 6px; transition: background 0.3s;
    animation: alive 3s ease-in-out infinite;
  }
  .refresh-dot.loading { background: var(--accent); animation: pulse 0.8s infinite; }
  .refresh-dot.err { background: var(--err); animation: none; }
  @keyframes alive { 0%,100%{opacity:1}50%{opacity:0.4} }
  @keyframes pulse { 0%,100%{opacity:1}50%{opacity:0.3} }

  /* Data update animation */
  .fade-update { animation: fadeIn 0.3s ease-out; }
  @keyframes fadeIn { from{opacity:0.5}to{opacity:1} }

  /* Footer */
  .footer {
    margin-top: 48px; padding: 24px 0;
    display: flex; justify-content: center; align-items: center;
    font-size: 11px; color: var(--text-muted);
  }
  .footer a { color: var(--text-dim); }
  .footer a:hover { color: var(--text); }

  /* Modal */
  .modal-bg {
    display: none; position: fixed; inset: 0; background: rgba(0,0,0,0.7);
    z-index: 100; justify-content: center; align-items: center;
  }
  .modal-bg.open { display: flex; }
  .modal {
    background: var(--bg-raised); border: 1px solid var(--border-hover); border-radius: 6px;
    max-width: 700px; width: 90%; max-height: 80vh; overflow-y: auto;
    padding: 20px;
  }
  .modal-title { font-size: 14px; font-weight: 600; color: #f0f0f2; margin-bottom: 12px; display: flex; justify-content: space-between; }
  .modal-close { background: none; border: none; color: var(--text-muted); font-size: 18px; cursor: pointer; padding: 4px 8px; }
  .modal-close:hover { color: var(--text); }
  .modal-row { display: flex; gap: 8px; padding: 4px 0; font-size: 12px; border-bottom: 1px solid var(--border); }
  .modal-row:last-child { border-bottom: none; }
  .modal-lbl { color: var(--text-muted); min-width: 80px; font-weight: 500; text-transform: uppercase; font-size: 10px; letter-spacing: 0.04em; padding-top: 2px; }
  .modal-val { color: var(--text); word-break: break-all; }
  .modal-val.mono { font-family: ui-monospace, monospace; font-size: 11px; }
  .modal-err {
    background: #1a1111; border: 1px solid #332222; border-radius: 4px;
    padding: 8px 10px; font-family: ui-monospace, monospace; font-size: 11px;
    color: #f7768e; white-space: pre-wrap; word-break: break-all; max-height: 200px;
    overflow-y: auto;
  }

  footer { margin-top: 48px; font-size: 11px; color: var(--text-muted); }
</style>
</head>
<body>
<div class="wrap">

  <div class="hdr">
    <h1>Turnscale <span>/ {{.Hostname}}</span> {{if .TotalRequests}}<span style="font-size:11px;color:var(--text-muted);font-weight:400">&middot; {{.TotalRequests}} requests proxied</span>{{end}} <span class="refresh-dot" id="refresh-dot" style="position:relative;top:-1px"></span></h1>
    <nav>
      <a href="/ui/" class="on">dashboard</a>
      {{if .IsAdmin}}<a href="/ui/audit">audit</a>{{end}}
    </nav>
  </div>

  <div class="who">
    <strong>{{if .Caller.IsTagged}}{{.Caller.Node}}{{else}}{{.Caller.DisplayName}}{{end}}</strong>
    {{if not .Caller.IsTagged}} &middot; {{.Caller.UserLogin}}{{end}}
    &middot; {{.Caller.Node}}
    {{if .Caller.TailscaleIP}} &middot; {{.Caller.TailscaleIP}}{{end}}
    {{if .IsAdmin}} &middot; <span class="admin">admin</span>{{end}}
    {{if .HasGrants}} &middot; <span class="grants">tailscale grants</span>{{end}}
    {{range .Caller.Tags}} &middot; <span class="tag">{{.}}</span>{{end}}
  </div>

  {{if and .IsAdmin .Chart}}
  <div id="section-chart">
  <div class="label">Requests &middot; last 24h</div>
  <div class="chart-totals">
    <span><span class="ct-val" style="color:var(--ok)">{{.ChartTotal}}</span> total</span>
    {{if .ChartErrors}}<span><span class="ct-val" style="color:var(--err)">{{.ChartErrors}}</span> errors</span>{{end}}
    {{if .ChartDenied}}<span><span class="ct-val" style="color:#e0af68">{{.ChartDenied}}</span> denied</span>{{end}}
  </div>
  <div class="chart-wrap">
    <div class="chart-yaxis">
      <span>{{.ChartMax}}</span>
      <span>{{half .ChartMax}}</span>
      <span>0</span>
    </div>
    <div class="chart">
      {{range .Chart}}
      <div class="chart-bar">
        <div class="chart-tip">
          <span class="ct-h">{{.Label}}:00</span> &mdash; <span class="ct-ok">{{.Total}}</span> req{{if .Errors}}, <span class="ct-err">{{.Errors}} err</span>{{end}}{{if .Denied}}, <span class="ct-deny">{{.Denied}} denied</span>{{end}}
          {{range .Callers}}<div class="ct-row">{{.Caller}} &rarr; {{.Server}} <span class="ct-cnt">{{.Count}}</span></div>{{end}}
        </div>
        <div class="ok-part" style="height:{{.Height}}%"></div>
        {{if .DenyH}}<div class="deny-part" style="height:{{.DenyH}}%"></div>{{end}}
        {{if .ErrH}}<div class="err-part" style="height:{{.ErrH}}%"></div>{{end}}
      </div>
      {{end}}
    </div>
  </div>
  <div class="chart-labels">
    {{range .Chart}}{{if or (eq .Label "00") (eq .Label "06") (eq .Label "12") (eq .Label "18")}}<span>{{.Label}}</span>{{else}}<span></span>{{end}}{{end}}
  </div>
  </div>
  {{end}}

  <div id="section-servers">
  <div class="label" style="display:flex;align-items:center;justify-content:space-between">
    <span>Servers &middot; {{.HealthyCount}}/{{len .Servers}} healthy &middot; {{.TotalTools}} tools</span>
    <input id="tool-search" type="text" placeholder="search tools..." oninput="filterTools(this.value)" style="font-size:11px;padding:3px 8px;width:160px;background:var(--bg-raised);color:var(--text);border:1px solid var(--border);border-radius:3px">
  </div>

  {{if not .Servers}}
  <div style="padding:16px;background:#1a1511;border:1px solid #332a22;border-radius:4px;color:#e0af68;font-size:13px;margin-bottom:16px">
    No servers configured. <a href="#" onclick="document.querySelector('.add-srv details').open=true;return false">Add a server</a> or edit <code>gateway.yaml</code>.
  </div>
  {{else if eq .TotalTools 0}}
  <div style="padding:16px;background:#1a1511;border:1px solid #332a22;border-radius:4px;color:#e0af68;font-size:13px;margin-bottom:16px">
    No tools discovered. Servers are configured but none returned tools from MCP <code>tools/list</code>. Check that backends are running and responding to MCP protocol.
  </div>
  {{end}}

  <table class="srv-tbl">
    <thead>
      <tr>
        <th style="width:20px"></th>
        <th style="width:180px">Name</th>
        <th style="width:60px">Access</th>
        <th>Tools</th>
        {{if .IsAdmin}}<th style="width:100px;text-align:right">24h</th><th style="width:30px"></th>{{end}}
      </tr>
    </thead>
    <tbody>
    {{range .Servers}}
    <tr class="srv-main{{if not .Healthy}} srv-down{{end}}" onclick="var el=this.nextElementSibling;if(el&&el.classList.contains('srv-expand')){el.querySelector('.srv-expand-inner').classList.toggle('open')}">
      <td><span class="srv-dot {{if .Healthy}}up{{else}}down{{end}}"></span></td>
      <td class="sn">{{.Name}} <span class="dim" style="font-weight:400">{{.Transport}}</span></td>
      <td>{{if .Allowed}}<span class="ok">granted</span>{{else}}<span class="no">denied</span>{{end}}</td>
      <td class="tools-cell">
        {{- if .ToolCount}}<span class="dim">{{.ToolCount}}</span> {{end -}}
        {{- range $i, $t := .Tools -}}
          {{- if lt $i 4 -}}
            {{- if $i}}, {{end -}}
            <span{{if $t.Denied}} class="denied"{{end}}>{{$t.Name}}</span>
          {{- end -}}
        {{- end -}}
        {{- if gt .ToolCount 4}} ...{{end -}}
      </td>
      {{if $.IsAdmin}}
      <td class="dim" style="text-align:right">{{if .Stats}}{{.Stats.Total}} / {{printf "%.0f" .Stats.AvgLatency}}ms{{else}}-{{end}}</td>
      <td style="text-align:right" onclick="event.stopPropagation()">
        <form method="POST" action="/ui/servers/delete" style="display:inline" onsubmit="return confirm('Remove server {{.Name}}? This will delete it from gateway.yaml.')">
          <input type="hidden" name="name" value="{{.Name}}">
          <button type="submit" class="icon-btn danger" title="Remove" onclick="event.stopPropagation()">&#10005;</button>
        </form>
      </td>
      {{end}}
    </tr>
    <tr class="srv-expand"><td></td><td colspan="{{if $.IsAdmin}}5{{else}}3{{end}}">
      <div class="srv-expand-inner">
        <div>
          {{if .Error}}<div class="srv-err">{{.Error}}</div>{{if not .Healthy}}<div class="srv-url">{{.URL}}</div>{{end}}{{end}}
          {{if .Tools}}
          <div class="srv-tools-full">
            {{- range $i, $t := .Tools -}}
              {{- if $i}}, {{end -}}
              <span{{if $t.Denied}} class="denied"{{end}}>{{$t.Name}}</span>
            {{- end -}}
          </div>
          {{end}}
          {{if $.IsAdmin}}
          <div class="edit-form">
            <form method="POST" action="/ui/servers/edit" onclick="event.stopPropagation()">
              <input type="hidden" name="name" value="{{.Name}}">
              <div class="row">
                <label>URL</label>
                <input name="url" value="{{.URL}}" placeholder="http://localhost:8091/mcp">
              </div>
              <div class="row">
                <label>Transport</label>
                <select name="transport">
                  <option value="streamable-http"{{if eq .Transport "streamable-http"}} selected{{end}}>streamable-http</option>
                  <option value="sse"{{if eq .Transport "sse"}} selected{{end}}>sse</option>
                  <option value="stdio"{{if eq .Transport "stdio"}} selected{{end}}>stdio</option>
                </select>
                <button type="submit">save</button>
              </div>
            </form>
          </div>
          {{end}}
        </div>
      </div>
    </td></tr>
    {{end}}
    </tbody>
  </table>

  {{if .IsAdmin}}
  <div class="add-srv">
    <details>
      <summary>Add server</summary>
      <form method="POST" action="/ui/servers">
        <div class="form-row">
          <input name="name" placeholder="name" required>
          <input name="url" placeholder="http://localhost:PORT/mcp" required>
          <select name="transport">
            <option value="streamable-http" selected>streamable-http</option>
            <option value="sse">sse</option>
            <option value="stdio">stdio</option>
          </select>
          <button type="submit">add</button>
        </div>
      </form>
    </details>
  </div>
  {{end}}
  </div>

  <div class="pols">
    <div class="label">Access Policies &middot; first match wins</div>
    {{range $i, $p := .Policies}}
    <div class="pol{{if $p.IsActive}} you{{end}}">
      <span class="pol-name">{{$p.Name}}</span>
      {{if $p.IsActive}}<span class="you-tag">you</span>{{end}}
      <div class="pol-detail">
        {{if $p.Identity}}match {{range $j, $v := $p.Identity}}{{if $j}}, {{end}}<code>{{$v}}</code>{{end}}{{end -}}
        {{if $p.Tags}}tags {{range $j, $v := $p.Tags}}{{if $j}}, {{end}}<code>{{$v}}</code>{{end}}{{end -}}
        {{if $p.Allow}} &rarr; allow {{range $j, $v := $p.Allow}}{{if $j}}, {{end}}<code>{{$v}}</code>{{end}}{{end -}}
        {{if $p.Deny}} &rarr; deny {{range $j, $v := $p.Deny}}{{if $j}}, {{end}}<code>{{$v}}</code>{{end}}{{end -}}
        {{if $p.DenyTools}} &middot; deny tools {{range $j, $v := $p.DenyTools}}{{if $j}}, {{end}}<code>{{$v}}</code>{{end}}{{end}}
      </div>
    </div>
    {{end}}
  </div>

  {{if .IsAdmin}}
  <div class="activity" id="section-activity">
    <div class="label">Recent Activity</div>
    {{if .RecentAudit}}
    <table>
      <thead>
        <tr><th>Time</th><th>Caller</th><th>Server</th><th>Method</th><th>Tool</th><th>ms</th><th>Status</th></tr>
      </thead>
      <tbody>
        {{range .RecentAudit}}
        <tr onclick="showModal(this)" data-ts="{{.Timestamp}}" data-caller="{{.Caller}}" data-ip="{{.CallerIP}}" data-node="{{.Node}}" data-tags="{{.Tags}}" data-server="{{.Server}}" data-method="{{.Method}}" data-tool="{{.Tool}}" data-latency="{{.LatencyMs}}" data-status="{{.Status}}" data-error="{{.Error}}" data-id="{{.ID}}" data-has-rec="{{hasRec $.RecIDs .ID}}">
          <td class="ts">{{.Timestamp}}</td>
          <td>{{.Caller}}</td>
          <td>{{.Server}}</td>
          <td>{{.Method}}</td>
          <td class="mono">{{.Tool}}</td>
          <td>{{.LatencyMs}}</td>
          <td class="s-{{.Status}}">{{.Status}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    {{else}}
    <div class="empty">No recent activity</div>
    {{end}}
  </div>
  {{end}}

  <div class="footer">
    <a href="https://tangled.sh/scottlanoue.com/turnscale" target="_blank">Turnscale v{{.Version}}</a>
  </div>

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
  if (d.hasRec === 'true') {
    html += '<div class="modal-row"><span class="modal-lbl">Recording</span><span class="modal-val"><a href="/ui/session/' + esc(d.id) + '">View full session</a></span></div>';
  }
  document.getElementById('modal-title').textContent = d.method + (d.tool ? ' / ' + d.tool : '') + ' → ' + d.server;
  document.getElementById('modal-body').innerHTML = html;
  document.getElementById('modal').classList.add('open');
}
document.addEventListener('keydown', function(e) {
  if (e.key === 'Escape') document.getElementById('modal').classList.remove('open');
});

// Smart refresh — update sections without full page reload
(function() {
  var dot = document.getElementById('refresh-dot');
  var interval = 30000;

  function refresh() {
    if (document.getElementById('modal').classList.contains('open')) return; // skip if modal open
    dot.className = 'refresh-dot loading';
    fetch('/ui/', {headers: {'Accept': 'text/html'}})
      .then(function(r) { return r.text(); })
      .then(function(html) {
        var parser = new DOMParser();
        var doc = parser.parseFromString(html, 'text/html');
        // Preserve search input
        var search = document.getElementById('tool-search');
        var searchVal = search ? search.value : '';
        // Update sections
        ['section-chart', 'section-activity'].forEach(function(id) {
          var fresh = doc.getElementById(id);
          var current = document.getElementById(id);
          if (fresh && current) {
            current.innerHTML = fresh.innerHTML;
            current.classList.add('fade-update');
            setTimeout(function() { current.classList.remove('fade-update'); }, 300);
          }
        });
        // Update server stats (just the header label) without replacing expanded state
        var freshLabel = doc.querySelector('#section-servers .label span');
        var curLabel = document.querySelector('#section-servers .label span');
        if (freshLabel && curLabel) curLabel.textContent = freshLabel.textContent;
        // Restore search
        if (searchVal) {
          var s = document.getElementById('tool-search');
          if (s) { s.value = searchVal; filterTools(searchVal); }
        }
        dot.className = 'refresh-dot';
      })
      .catch(function() {
        dot.className = 'refresh-dot err';
      });
  }

  setInterval(refresh, interval);
})();
function filterTools(q) {
  q = q.toLowerCase();
  // Style matches in expanded tool lists
  document.querySelectorAll('.srv-tools-full span').forEach(function(el) {
    var txt = el.textContent.trim();
    if (!txt || txt === ',') return;
    if (!q) {
      el.style.color = ''; el.style.opacity = '';
    } else if (txt.toLowerCase().includes(q)) {
      el.style.color = '#9ece6a'; el.style.opacity = '1';
    } else {
      el.style.color = ''; el.style.opacity = '0.15';
    }
  });
  // Style matches in collapsed tool cells
  document.querySelectorAll('.tools-cell span').forEach(function(el) {
    var txt = el.textContent.trim();
    if (!txt || txt === '...') return;
    if (!q) {
      el.style.color = ''; el.style.opacity = '';
    } else if (txt.toLowerCase().includes(q)) {
      el.style.color = '#9ece6a'; el.style.opacity = '1';
    } else {
      el.style.color = ''; el.style.opacity = '0.15';
    }
  });
  // Auto-expand rows with matches
  document.querySelectorAll('.srv-expand-inner').forEach(function(el) {
    if (!q) { el.classList.remove('open'); return; }
    if (q.length < 2) return;
    var has = false;
    el.querySelectorAll('.srv-tools-full span').forEach(function(s) {
      if (s.textContent.toLowerCase().includes(q)) has = true;
    });
    if (has) el.classList.add('open');
    else el.classList.remove('open');
  });
}
</script>
</body>
</html>
`

const sessionHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<link rel="icon" href="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'><circle cx='16' cy='16' r='14' fill='%239ece6a'/></svg>">
<title>Session Recording #{{.AuditID}}</title>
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
  .meta { font-size: 13px; color: var(--text-dim); margin-bottom: 24px; }
  .meta strong { color: var(--text); font-weight: 500; }
  .label {
    font-size: 11px; font-weight: 600; color: var(--text-muted); text-transform: uppercase;
    letter-spacing: 0.08em; margin-bottom: 8px;
  }
  .code-block {
    background: var(--bg-raised); border: 1px solid var(--border); border-radius: 4px;
    padding: 16px; margin-bottom: 24px; overflow-x: auto;
    font-family: ui-monospace, 'SF Mono', monospace; font-size: 12px;
    line-height: 1.6; color: var(--text-dim); white-space: pre-wrap; word-break: break-all;
  }
  .s-ok { color: var(--ok); }
  .s-error { color: var(--err); }
  .s-denied { color: var(--warn); }
</style>
</head>
<body>
<div class="wrap">
  <div class="hdr">
    <h1>Turnscale <span>/ session #{{.AuditID}}</span></h1>
    <nav>
      <a href="/ui/">dashboard</a>
      <a href="/ui/audit">audit</a>
    </nav>
  </div>
  <div class="meta">
    <strong>{{.Row.Caller}}</strong> &middot; {{.Row.Server}} &middot; {{.Row.Method}}
    {{if .Row.Tool}} &middot; <code>{{.Row.Tool}}</code>{{end}}
    &middot; {{.Row.LatencyMs}}ms
    &middot; <span class="s-{{.Row.Status}}">{{.Row.Status}}</span>
    &middot; {{.Row.Timestamp}}
  </div>
  <div class="label">Request</div>
  <div class="code-block">{{.Request}}</div>
  <div class="label">Response</div>
  <div class="code-block">{{.Response}}</div>
</div>
</body>
</html>
`

