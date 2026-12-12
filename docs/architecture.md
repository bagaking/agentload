# Agent Load Architecture

This page is the contributor-facing map of the Go backend and the native shell.
It describes how local evidence is acquired, aggregated into a snapshot,
persisted, and delivered to the three consumers (web UI, native popover, tray).
Everything runs in one process on the loopback interface; there is no network
egress and no privileged helper. File references use file names, not line
numbers.

## Layered overview

```
            ACQUISITION                      AGGREGATION                 DELIVERY
 ps/lsof ──> process.go ─┐
             process_io* │
 ~/.claude   evidence_index.go ──> observer.go ──> Snapshot ──> tray.go ──> server.go ──┬─> web UI (ui/src)
 ~/.codex   transcripts.go───────┘ diagnostics.go   (types.go)  history.go   (sanitize) ├─> WKWebView popover
 ~/.trae/cli                  metric_semantics.go              │                   └─> tray title/menu
 OS counters ──> system_resources*.go ──> /api/system-resources│
                 system_thermal*.go                        history.jsonl
 token JSONL ──> live_token_rate.go ──┬────────────> /api/live-token-rate
                                      └─> throughput.jsonl minute facts
 app lifecycle ─> lifecycle.go ────────────────────> lifecycle.jsonl
```

## 1. Acquisition

### Processes and evidence

`agent_registry.go` declares process identity, discovery, transcript parsing,
output usage and trajectory decoding independently. See the generated
[capability matrix](coding-agent-evidence-adapters.md) and `/api/capabilities`
for each adapter's evidence. For example, Gemini has transcript and usage
decoders, while OpenCode and Hermes have transcript readers without output
decoders. Cursor provides session evidence through its own transcripts. The
Cursor application may host another agent and is excluded from agent PID counts.

`process.go` reads `ps` for the current UID. Registered matchers in
`agent_process.go` check executable or interpreter identity, excluding support
processes and incidental argument text. The parent chain supplies the host app.
One batch of `lsof` looks for open transcripts. A partial result becomes a note.
Command-line session hints can also locate priority files. Per-PID disk rates
come from successive counter samples in `process_io*.go`.

`evidence_index.go` tracks file metadata for snapshots, the throughput sampler
and archive recovery. Adapter discovery owns directory traversal. FSEvents
updates the index between scans. Dropped events, buffer overflow or failed
discovery leave an explicit coverage gap and schedule reconciliation. Recovery
retains the gap until a stable scan succeeds.

### Transcript scans

| Stage | Owner | Contract |
| --- | --- | --- |
| Share work | `transcripts_cache.go` | A scan key includes roots, priority files and timing configuration. Concurrent callers join a single scan. The cache and waiters share an immutable result. Each caller receives an independent copy. The default TTL is 60 seconds and an evidence revision change invalidates it. A full read cannot reuse a tail-only parse, even if the file has only grown. |
| Choose files | `transcripts_candidates.go` | Count candidates within the history horizon. Defer older non-priority files outside the foreground window of 80 idle gaps, clamped to 2–6 hours. Keep priority files eligible, including a tail read for a quiet file. |
| Plan reads | `transcripts.go` | Reuse unchanged results. Append only to an eligible, newline-terminated prefix. Changed failures are retried immediately, unchanged failures after a minute. A failed file may still yield useful evidence and a local diagnostic. |
| Execute reads | `transcripts_workers.go` | Full, tail and append jobs share a worker pool implementation capped at four workers per batch. Cancelled jobs leave their files eligible for retry. |
| Decode records | `agent_transcript.go`, `transcripts_trace.go`, `transcripts_usage.go` | Claude, Codex, Trae and Grok share the JSONL read loop. CodexL lanes require a full read with sidecars. Cursor handles batched writes in `agent_cursor.go`. Multi-session stores and other formats use `agent_extra_transcripts.go`. |
| Build intervals | `metrics.go` | Session and burst spans use the configured minimum interval and idle gap. Peaks and trends read these intervals. |

Cancellation, incomplete discovery and revision changes during a scan prevent
publication to the TTL cache and durable history. A cancelled waiter can leave
without stopping the owner. Per-file parser errors keep their scope on both
fresh and cached reads. See `transcripts_cache_test.go`,
`transcripts_scan_test.go` and `transcript_resilience_test.go` for these cases.

### Independent samplers

`live_token_rate.go` polls recent files with a registered usage decoder every
30 seconds. Newly seen files, replaced or truncated files, counter rollbacks
and collection gaps over 300 seconds establish new baselines. Only observed
output counts or safe counter deltas enter the one-second session buckets.
A sparse cumulative delta is spread over its observed interval. The displayed
rate uses a trailing 300-second wall-time window. A complete observer snapshot
updates project attribution. Missing or conflicting assignments remain under
`unassigned`. A partial snapshot leaves the previous mapping intact.

The sampler closes non-overlapping minute facts independently of snapshot
refresh. Clients read published samples without advancing cursors. See
[metric semantics](agent-load-metric-semantics.md) for partial coverage,
freshness and the difference between a measured zero and an unavailable rate.

`system_resources*.go` samples whole-machine counters every two seconds.
CPU and network rates require two observations. The macOS thermal state in
`system_thermal*.go` reports pressure. `self_resources.go` measures the app's
own resource use independently of machine and agent totals.

## 2. Aggregation — `Observer.Snapshot` (`observer.go`)

1. Discover processes, merge their evidence roots and request the shared
   transcript scan. If the OS query fails, mark the sample incomplete and
   show last-known rows when available.
2. `observer_mapping.go` resolves each PID once. Parsed transcript IDs take
   precedence over command hints and filename evidence. Conflicts appear in
   snapshot notes. Recent transcript-only sessions remain visible for ten
   idle gaps, clamped to 15–60 minutes. Unmapped processes contribute only
   process pressure and resources.
3. `observer_sessions.go` interprets each session once. `metric_semantics.go`
   supplies the facts reused by current counters, tool rows and project
   summaries. Missing event timing gives unknown freshness. Only recent
   activity qualifies as movement. The review cue requires an idle main
   session with sufficiently complete movement evidence. Stale and partially
   observed idle sessions retain unknown attention state.
4. `observer_attribution.go` resolves the project and Git worktree. Parsed
   project or working directory evidence outranks storage paths and config
   roots. A process working directory, when supplied, is weaker evidence.
   `observer_projects.go` groups by project, checkout and tool. Attention
   shares use sessions if PIDs span projects or no PID is mapped.
5. `observer_processes.go` reuses the same PID mappings for role evidence,
   runtime and host summaries. Sessions sharing a process report the full
   process resources and disclose overlap in `shared_process_count`.
   `observer_workitems.go` groups by project, tool and freshness and
   deduplicates mapped PIDs within each group.
6. `observer_risk.go` builds coordination signals from the projected facts.
   `diagnostics.go` combines these with coverage gaps, baselines, capability
   states and system readings. The snapshot includes the metric registry
   and the capability matrix so clients can explain missing evidence.

The tray and cold HTTP reads bind the refresh slot before scanning. A single
commit path checks the last complete sample before appending history. It
reuses an already published slot and rejects an older observation that arrives
late. Partial scans never claim a durable slot.

## 3. Persistence (`history.go`, `throughput_history.go`, `internal/trajectory`)

- After each refresh, `trayApp.rememberSnapshot` converts the snapshot into a
  `HistorySample` (current metrics, summary, coordination-risk subset, project
  rows, and runtime/host-app summaries) and appends one JSONL line to
  `Config.HistoryFile` (default
  `~/Library/Application Support/AgentLoad/history.jsonl`). The append runs
  under the process-local `historyFileMu` and the cross-process
  `internal/historyfile` lock *before* taking the snapshot lock, so
  `/api/snapshot` readers never wait on disk I/O. Append failures surface as
  `history.last_write_error` plus a snapshot note.
- Retention is 30 days (`historyRetentionWindow`), enforced in memory on every
  append and on load. Corrupt lines are counted, not fatal.
- **Compaction** happens at load (`loadLocalHistoryState`): when the file holds
  materially more lines than the retained window (excess > 500 lines or > 25%
  of retained), `rewriteHistorySampleFile` rewrites it atomically via a temp
  file + sync + rename. Load/compaction and append hold the same stable lock
  file, so a second app instance cannot append into the file being replaced.
- `throughput.jsonl`, beside the main history file, uses a versioned envelope
  with `minute_fact` and `legacy_rolling_rate` records. Minute facts are keyed by
  minute end; the in-memory view retains 30 days. The sampler passes its
  observation time
  into the store, so retention uses the same clock as the sampled fact rather
  than an unrelated wall-clock read. `buildThroughputTrendWindows` derives
  independent `minute:60`, `minute:300`, and `minute:900` series, then computes
  `MAX`, nearest-rank `P95`, `AVG`, and fresh `CUR(<window>)` before applying the
  240-point display cap. Any missing minute invalidates the affected rolling
  point and remains a visible gap.
- Durable throughput history is a revision journal. Startup and continuous
  maintenance fold identical fact keys, preserve numeric online evidence over
  session replay, and keep legacy windows separate. Cold facts remain in monthly
  gzip archives; archives commit before an atomic hot-file replacement. Unknown,
  corrupt or incomplete records prevent replacement. Maintenance admission is
  checked at most once per minute, with hourly cold rollover or an 8 MiB hot
  journal trigger. Retention of the in-memory view does not delete archived facts.
- Startup migrates old main-history rolling-rate fields in batches of 256 into
  versioned `legacy:<seconds>` series. Appends deduplicate by timestamp and
  window, so a crash is resumable. Only after all batches succeed does an atomic
  rewrite remove the old field. Legacy rates are never approximated into minute
  facts, combined with current summaries, or exposed as current evidence.
- `lifecycle.jsonl`, beside the main history file, is a local diagnostic trace
  for the Agent Load process itself. It records startup, startup/run failures,
  heartbeat, explicit quit requests, catchable termination-signal receipt,
  normal shutdown begin/complete, panic stacks, recorded snapshots, and aborted
  snapshot scans. Snapshot lifecycle records contain aggregate counts and
  runtime/host-app summaries only; they do not store process command lines,
  transcript paths, or transcript contents, and they are not part of metric
  history semantics.
- `scripts/run_agentload_watched.sh` is the development launcher for process
  disappearance investigations. It runs the built app binary as a child process
  and writes `watcher/watcher.jsonl`, `watcher/stdout.log`,
  `watcher/stderr.log`, and `watcher/agentload.pid` under the same local
  support directory. It records one run by default and does not auto-restart;
  `--replace` first asks an already running local instance to quit through the
  quit endpoint rather than killing it. When submitted through `launchd`, it must
  use `--hold-after-exit` so the watcher records the child exit and stays alive
  instead of letting `launchd` relaunch the app. The watcher evidence is
  diagnostic only and remains separate from history, throughput, and lifecycle
  metric semantics.
- Retained main-history samples feed `buildRealtimeTrendWindows` and
  `buildProjectHeatmapWindows`; retained throughput facts feed only
  `buildThroughputTrendWindows`. Transcript lanes in `trends` come directly from
  span data, so all sources stay independent.

### Trajectory source index (`internal/trajectory`)

- The Trajectory source-backed SQLite layout stores identities, checkpoints,
  sparse replay ranges, search candidates and irreproducible exceptions. Current
  exception blocks use the existing exact reference codec, stay within one source
  and replay range, and target 16 KiB with at most 64 facts. Public query budgets
  count materialized DTOs. Missing raw evidence stays missing.
- Older per-fact exceptions upgrade in bounded transactions inside that same
  database. Independent full-field readback, logical/control digests, persistent
  progress and capacity admission protect each replacement. Offline maintenance
  can also pack sparse leaf pages by moving private row IDs in bounded same-table
  transactions, then reclaim free pages incrementally. Public locators remain
  stable; current runtime reads only the current block format. Whole-shadow
  cutover belongs to older fact/projection migrations, not this in-place upgrade.

## 4. Delivery

- `tray.go` starts the samplers, HTTP server and menu. `tray_refresh.go` keeps
  one active and one pending refresh slot. Repeated requests for the active,
  pending or last completed slot share that slot ID. Slots span at least 30s.
  The background scan timeout is `clamp(lookback/10, 90s, 5m)`.
- `server.go` registers the routes. `server_loopback.go` restricts the listener
  and request hosts to loopback and checks browser origins on control POSTs.
  Trajectory enforces its own origin and access rules. The default listener is
  `127.0.0.1:8642` and uses an ephemeral loopback port if occupied.
- `server_snapshot.go` serves the last complete observation or runs a cold scan
  with a timeout of `clamp(lookback/10, 45s, 5m)`. A matching slot ETag returns
  `304` before redaction. The response cache shares JSON and optional gzip
  bytes by slot and generation time. Incomplete evidence gets `no-store` and
  no ETag, so a subsequent complete scan can use the same slot. Only complete
  observations enter history.
- `server_redaction.go` projects public settings and redacts copies of shared
  records. `server_redaction_text.go` handles command arguments and paths.
  `server_assets.go` serves the embedded UI. `server_apps.go` resolves icons
  and opens observed host apps. See the [API reference](api-reference.md).
- `tray_shutdown.go` runs cleanup once, whether invoked by the native exit
  callback or after the systray loop returns. It cancels refreshes and waits
  up to 5s in total for the menu, refresh, status, paint and heartbeat workers.
  It then closes the popover and HTTP service, stops the token sampler, joins
  archive recovery, closes Trajectory and releases the evidence index and
  system sampler.

## 5. Consumers

- **Web UI**. `ui/src/main.tsx` composes the popover at `/` and the workbench
  at `/dashboard`. The shell owns host messages, resize, panel loading and
  refresh controls. `popover/` handles live scopes and hover inspectors.
  `dashboard/` renders the full Live report. Both reuse `projects/`,
  `processes/` and `lib/metricSemantics.ts` for evidence and metric selection.
  The style entry point loads the shared base before surface overrides.
- **Workbench**. `workbench/` manages Traces, Knowledge and Live. The route
  stores `tab`, `trace`, `event` and `q`. Protected views use the same access
  check as the popover and load records through `traj.query` and `traj.get`.
  Losing access unmounts the reader. Live requires no content authorization.
- **Snapshot refresh**. `snapshot/useSnapshotController.ts` owns the complete
  snapshot, pending scan progress, ETag and scheduling. `snapshot/refresh.ts`
  requests a slot from `/api/refresh` and waits for it on `/api/snapshot`
  with delays from 0.5 to 8 seconds. Partial responses only update progress.
  Automatic reads use the ETag and preserve the viewport and focus.
  Cadences are 30s, 60s, 2m, 5m (default) and manual. Reading defers automatic
  refreshes to a 60s minimum. Hiding pauses automatic refreshes. Returning
  requests a refresh when the selected interval has elapsed. A manual request
  can finish while hidden. The System view samples `/api/system-resources`
  every two seconds while visible.
- **Native popover** (`native_popover_darwin.go` / `.m` / `.h`): on darwin+cgo
  builds the status-item click opens an NSPanel hosting a WKWebView pointed at
  the same loopback popover URL — there is **no second data path**; the
  popover is the web UI. The web view exposes two script message handlers:
  `agentLoadResize` (panel resize, clamped to the screen) and
  `agentLoadAction` (`close` / `open_dashboard` / `quit`; `open_dashboard`
  may carry a workbench `query` whose `tab`, `trace`, `event` and `q` items,
  1–512 characters each, are copied onto the dashboard URL); navigation is
  restricted to the server's own loopback origin, and external links open in
  the default browser. `native_popover_stub.go` makes non-darwin builds fall
  back to opening the dashboard in a browser.
- **Menu bar** (`tray_status.go`) shows recent activity, known sessions,
  memory and disk use, output tokens per second, and network rates on the
  native two-line display. Menu rows add project focus, daily and weekly
  peaks and scan coverage. `tray.go` handles Open Dashboard, Refresh Now
  and Quit.

## 6. Cadence table

| What | Cadence | Owner |
| --- | --- | --- |
| Background snapshot refresh | At startup and per requested slot, default timer 5m, slot floor 30s | `tray_refresh.go` |
| On-demand snapshot build | Cold start without a cached snapshot | `server_snapshot.go` |
| Transcript scan TTL cache | 60s (`-cache-ttl`) | `transcripts_cache.go` |
| Foreground transcript window | `idle_gap × 80`, clamped 2h–6h (default 2h); older files deferred | `transcripts.go` |
| Background system resource sampler | 2s | `system_resources.go` |
| Background output-token sampler | 30s; trailing window 300s; stale after 5m | `live_token_rate.go` |
| UI auto-refresh cycle (POST `/api/refresh` + ETag polls) | selected refresh interval (default 5m); slot polls back off 0.5s→8s; deferred to a 60s floor while the user is reading | `ui/src/snapshot/useSnapshotController.ts` |
| UI `/api/system-resources` poll | 2s while the System deck is visible | `ui/src/system/useLiveSystemResources.ts` |
| UI `/api/live-token-rate` poll | 30s while the popover or dashboard is visible | `ui/src/live/useLiveTokenRate.ts` |
| Per-PID disk I/O rates | delta per process-scan batch | `process_io.go` |
| Main history JSONL append | Once per committed snapshot | `tray_refresh.go`, `history.go` |
| Throughput minute-fact append | once per fully covered closed minute | `live_token_rate.go`, `throughput_history.go` |
| History retention / compaction | 30d in-memory retention; history compaction at load; throughput revision folding at load and during operation | `history.go`, `throughput_history.go`, `throughput_maintenance.go` |
| Tray status and tooltip | Every 2s and on refresh | `tray_status.go` |
| Tray menu rows | On background refresh | `tray_status.go` |
