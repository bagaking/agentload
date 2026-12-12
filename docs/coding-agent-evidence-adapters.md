# Coding Agent Evidence Adapters

Status: approved implementation direction.

## User Requirement

Define one IOC mechanism for coding agents such as Codex, Claude, Gemini,
Trae/TraeX, OpenCode, Cursor, Hermes, OpenClaw, and Pi. When a coding-agent
adapter is injected, that adapter determines which local evidence roots and
files are eligible and which directories must be filtered. Optimize the code
structure while controlling system entropy.

## Product Boundary

- Use one code-owned agent registry assembled at the application composition
  root. Do not add a DI framework.
- Make adapters capability-oriented. Process identity, evidence discovery,
  transcript parsing, output-usage decoding, and display metadata are distinct
  capabilities; an agent may implement only the capabilities backed by local
  evidence.
- Keep filter and file-layout rules inside the owning adapter. User
  configuration may enable an adapter or override a root, but it must not define
  arbitrary include/exclude glob semantics.
- Unknown or changed evidence layouts produce an explicit evidence gap. Do not
  fall back to a broad recursive scan and do not synthesize sessions, projects,
  token usage, or throughput.
- Replace obsolete tool switches as their owning behavior moves into adapters.
  Do not retain compatibility dispatch, migration code, or parallel fallback
  paths.

## Initial Capability Truth

The table below is generated from the adapter registry
(`defaultCodingAgentRegistry` in `agent_registry.go`), which is the only place
that knows what each adapter actually parses. `TestCapabilityMatrixDocMatchesTheRegistry`
fails the build when the two disagree, so a capability change cannot ship
without the published table moving with it. Regenerate with:

```
UPDATE_CAPABILITY_MATRIX=1 go test . -run TestCapabilityMatrixDocMatchesTheRegistry
```

A cell reads `supported` only when the adapter holds the matching capability
slot. A nil slot renders `unsupported` — never an inferred parity.

<!-- BEGIN GENERATED CAPABILITY MATRIX -->
<!-- Generated from defaultCodingAgentRegistry by TestCapabilityMatrixDocMatchesTheRegistry. Do not edit by hand. -->

| Agent | Process identity | Evidence discovery | Transcript evidence | Output usage | Trajectory | Evidence read |
| --- | --- | --- | --- | --- | --- | --- |
| claude | supported | supported | supported | supported | supported | `projects/**/*.jsonl` |
| codex | supported | supported | supported | supported | supported | `sessions/YYYY/MM/DD/rollout-*.jsonl` |
| cursor | unsupported | supported | supported | unsupported | supported | `projects/<workspace>/agent-transcripts/<conversation>/<conversation>.jsonl`<br>`projects/<workspace>/agent-transcripts/<conversation>/subagents/<id>.jsonl` |
| gemini | supported | supported | supported | supported | unsupported | `tmp/**/chats/session-*.json(l)`<br>`antigravity-cli/brain/<session>/.system_generated/logs/transcript.jsonl` |
| grok | supported | supported | supported | supported | supported | `sessions/<cwd>/<session>/updates.jsonl` |
| hermes | supported | supported | supported | unsupported | unsupported | `state.db (read-only)` |
| openclaw | supported | supported | supported | supported | unsupported | `agents/*/sessions/*.jsonl` |
| opencode | supported | supported | supported | unsupported | unsupported | `storage/message/**`<br>`storage/*.db` |
| pi | supported | supported | supported | supported | unsupported | `agent/sessions/**.jsonl`<br>`agent/session-artifacts/**.jsonl` |
| trae | supported | supported | supported | supported | supported | `sessions/**/*.jsonl` |

- **cursor**: records carry no token, model or per-step time field, so throughput and step durations are unavailable; transcripts are written in batches, so recent movement can lag and idle sessions are not flagged for review; the Cursor app process stays host-app evidence
- **gemini**: the antigravity root carries created_at but no token field of any kind, so it contributes session spans only
- **grok**: usage is per-turn, not cumulative, and is repeated under usage.modelUsage.<model>
- **hermes**: usage is database-backed and not decoded
- **opencode**: usage is database-backed and not decoded

### Signal family coverage

| Agent | Signal family | State | Evidence |
| --- | --- | --- | --- |
| claude | `presence_resources` | observed | process identity |
| claude | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| claude | `recent_movement` | observed | transcript event timestamps |
| claude | `tokens_cost` | observed | output usage decoder |
| claude | `quota_windows` | unavailable | no local quota ledger registered |
| claude | `workspace_context` | observed | transcript/project evidence |
| claude | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| codex | `presence_resources` | observed | process identity |
| codex | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| codex | `recent_movement` | observed | transcript event timestamps |
| codex | `tokens_cost` | observed | output usage decoder |
| codex | `quota_windows` | unavailable | no local quota ledger registered |
| codex | `workspace_context` | observed | transcript/project evidence |
| codex | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| cursor | `presence_resources` | unavailable | process identity |
| cursor | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| cursor | `recent_movement` | partial | user-turn timestamps (minute precision)<br>transcript file modification time |
| cursor | `tokens_cost` | unavailable | output usage decoder |
| cursor | `quota_windows` | unavailable | no local quota ledger registered |
| cursor | `workspace_context` | observed | transcript/project evidence |
| cursor | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| gemini | `presence_resources` | observed | process identity |
| gemini | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| gemini | `recent_movement` | observed | transcript event timestamps |
| gemini | `tokens_cost` | observed | output usage decoder |
| gemini | `quota_windows` | unavailable | no local quota ledger registered |
| gemini | `workspace_context` | observed | transcript/project evidence |
| gemini | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| grok | `presence_resources` | observed | process identity |
| grok | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| grok | `recent_movement` | observed | transcript event timestamps |
| grok | `tokens_cost` | observed | output usage decoder |
| grok | `quota_windows` | unavailable | no local quota ledger registered |
| grok | `workspace_context` | observed | transcript/project evidence |
| grok | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| hermes | `presence_resources` | observed | process identity |
| hermes | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| hermes | `recent_movement` | observed | transcript event timestamps |
| hermes | `tokens_cost` | unavailable | output usage decoder |
| hermes | `quota_windows` | unavailable | no local quota ledger registered |
| hermes | `workspace_context` | observed | transcript/project evidence |
| hermes | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| openclaw | `presence_resources` | observed | process identity |
| openclaw | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| openclaw | `recent_movement` | observed | transcript event timestamps |
| openclaw | `tokens_cost` | observed | output usage decoder |
| openclaw | `quota_windows` | unavailable | no local quota ledger registered |
| openclaw | `workspace_context` | observed | transcript/project evidence |
| openclaw | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| opencode | `presence_resources` | observed | process identity |
| opencode | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| opencode | `recent_movement` | observed | transcript event timestamps |
| opencode | `tokens_cost` | unavailable | output usage decoder |
| opencode | `quota_windows` | unavailable | no local quota ledger registered |
| opencode | `workspace_context` | observed | transcript/project evidence |
| opencode | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| pi | `presence_resources` | observed | process identity |
| pi | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| pi | `recent_movement` | observed | transcript event timestamps |
| pi | `tokens_cost` | observed | output usage decoder |
| pi | `quota_windows` | unavailable | no local quota ledger registered |
| pi | `workspace_context` | observed | transcript/project evidence |
| pi | `consented_telemetry` | not_configured | runtime telemetry is opt-in |
| trae | `presence_resources` | observed | process identity |
| trae | `sessions_roles` | observed | evidence discovery<br>transcript evidence |
| trae | `recent_movement` | observed | transcript event timestamps |
| trae | `tokens_cost` | observed | output usage decoder |
| trae | `quota_windows` | unavailable | no local quota ledger registered |
| trae | `workspace_context` | observed | transcript/project evidence |
| trae | `consented_telemetry` | not_configured | runtime telemetry is opt-in |

<!-- END GENERATED CAPABILITY MATRIX -->

Registering an agent name is not evidence support. New capabilities require
real fixtures or an installed-source contract and focused parser/discovery
tests.

## Verified Limited Adapters

- Hermes process identity is backed by the installed upstream
  [NousResearch/hermes-agent](https://github.com/NousResearch/hermes-agent)
  entry-point and service contract: `hermes`, `hermes-agent`, `hermes-acp`,
  and `python -m hermes_cli.main`. Exact executable or Python module tokens
  match; incidental command arguments and the generic `run_agent` module do not.
- Hermes support reads session rows from `~/.hermes/state.db` in read-only mode.
  It preserves parent-session role metadata and stored token totals, emitting
  one `SessionTrace` per database session.
- The Cursor app is preserved as generic `.app` ancestry on an already verified
  coding agent process. The app process itself never creates an agent session
  or throughput source.
- Cursor agent transcripts are limited evidence. Accepted scope: 实时视图按项目
  显示 Cursor 会话，最近活动取文件修改时间；Trace 工作台和知识库能打开 Cursor
  对话；吞吐和逐步耗时标为不可用。
- `~/.cursor/projects/<workspace>/agent-transcripts/<conversation>/<conversation>.jsonl`
  is one conversation, and `<conversation>/subagents/<id>.jsonl` is one subagent
  it launched, whose parent is that conversation. A line is `role` plus
  `message.content` blocks (`text`, or `tool_use` with `name` and `input`), or a
  `turn_ended` record with `status` and `error` when a turn stops abnormally.
  Lines carry no message, turn or call id, no tool result, and no model, token
  usage or per-record time.
- Cursor times come from two sources only: the `<timestamp>` tag that opens a
  user turn, recorded to the minute with its UTC offset, and the transcript
  file modification time. Assistant steps and tool calls stay untimed in the
  trace workbench, so step durations are not computed. The adapter has no usage
  decoder, so Cursor sessions never enter output throughput.
- Cursor writes a transcript in batches, not as each step happens: an active
  conversation can go over an hour without a write. Recent movement therefore
  lags real work, and an idle Cursor session is not reported as waiting for
  review.
- The workspace directory name drops the leading `/` and replaces every
  character other than an ASCII letter or digit with `-`, so it cannot be
  decoded on its own. The project comes from an absolute tool-input path whose
  ancestor encodes to that name, which still works after the workspace is
  deleted, or else from the one existing directory that encodes to it. No match
  or several matches leave the session `unassigned`; `empty-window` holds
  windows without a folder and names no project.
- Cursor's IDE database is not read: its schema has token fields but no values
  (per-message `tokenCount` was zero across all 13990 stored messages and
  `usageData` empty for all 92 conversations on the survey machine), and the
  only populated number, `promptTokenBreakdown.totalUsedTokens`, measures
  context occupancy rather than consumption. Cursor's own hook logs are not
  read either: they are the app's internal diagnostics.
- Cursor usage stays unavailable: Cursor shows sessions and activity, and its
  usage is not imported. Cursor account usage, whether fetched with the Cursor
  login or imported from a CSV exported from Cursor's dashboard, covers the
  whole account across devices and carries no conversation id, so it cannot be
  attributed to the sessions and projects Agent Load shows.
- Gemini CLI support reads the `~/.gemini/tmp/**/chats/session-*` JSON/JSONL
  files. It derives project paths from message `cwd` and subtracts cached input
  before publishing input/output/reasoning totals. Its per-message output
  decoder feeds the existing live sampler.
- Grok is the one vendor whose on-disk record exceeds the existing parity bar:
  `~/.grok/sessions/<percent-encoded-cwd>/<session-id>/updates.jsonl` timestamps
  every line and records per-turn `inputTokens`/`outputTokens`/`cachedReadTokens`/
  `reasoningTokens` plus `costUsdTicks`. Two traps are locked by tests: the
  counts are per-turn (the output series falls between turns, so reading them as
  cumulative inflates the rate), and every counter is repeated under
  `usage.modelUsage.<model>`, which must not be summed twice.
- OpenClaw support reads `~/.openclaw/agents/*/sessions/*.jsonl`, with indexed
  and fallback layouts handled by the same bounded evidence walk. `openclaw`,
  `open-claw`, and the historical `penclaw` executable spellings normalize to
  the `openclaw` adapter.
- Pi support reads both `~/.pi/agent/sessions` and nested
  `~/.pi/agent/session-artifacts` JSONL. The generic `pi` executable is now an
  explicit adapter identity because its session layout is verified by parser
  fixtures; it is not inferred from unrelated command arguments.

## Discovery Contract

- Priority transcript paths already mapped from visible processes are read
  directly and never require a tree walk.
- Claude adapters own the `projects` layout, including verified subagent
  transcripts and explicit pruning of non-transcript branches.
- Codex adapters own `sessions`, `archived_sessions`, and `.codexl` lane-event
  layouts. Date-partitioned directories are pruned against the requested
  cutoff before visiting files.
- Trae adapters own the dated `sessions` layout and must prune `*.artifacts`
  subtrees before traversal.
- Gemini, OpenCode, Hermes, OpenClaw, and Pi own their configured local roots;
  database-backed sources are opened read-only and JSONL sources reuse the
  Observer's file cache and cutoff coverage.
- Directory traversal uses standard-library structured APIs and returns exact
  file metadata and surfaced errors. External `fd`, `find`, or shell pipelines
  are performance probes, not production dependencies.
- The Observer owns one FSEvents-maintained evidence index and injects it into
  snapshot collection and live throughput sampling. Adapter discovery performs
  the bounded cold reconciliation; warm reads consume indexed candidates with
  zero directory visits.
- Configured root spelling remains product-visible. Physical root and file keys
  resolve symlinks only inside index/watch ownership, so duplicate aliases do
  not launch duplicate discovery walks and nested watch roots have one owner.
- Filesystem events are classified by the owning adapter and update the index
  directly. Only events racing with a reconciliation enter the 4,096-distinct-
  file mutation buffer. Overflow and dropped events fail closed, expose an
  evidence gap for the recovery sample, and request one adapter-pruned
  reconciliation. Transcript files are not kept permanently open.

## Output Usage Contract

- The composition root injects the same registry into snapshot observation and
  live throughput sampling. A configured root does not imply usage support; the
  owning adapter must expose an output-usage decoder.
- Claude decodes verified message usage and keys growing-message deltas by
  session plus message id or UUID. Codex/CodexL and Trae/TraeX decode their
  verified cumulative and incremental output fields. Missing timestamps use the
  poll observation time; missing output fields produce no usage observation.
- Live decoding uses finite typed JSON envelopes. It does not lowercase whole
  records, decode generic maps, recurse through arbitrary keys, or call the full
  transcript token parser.
- Claude message dedupe is bounded during insertion with a 2,048-entry LRU;
  repeated updates move one existing entry and do not grow the ordering
  structure.
- Gemini, OpenClaw, and Pi expose per-message output decoders keyed by the
  upstream message id. OpenCode and Hermes remain transcript-only for live
  throughput because their current evidence is SQLite-backed.
- The live sampler requests the maximum six-hour foreground index coverage on
  startup, then locally selects files modified in its 15-minute live window.
  The watcher starts before the first snapshot, while live polling starts only
  after process-derived roots have joined the initial reconciliation. This
  avoids competing startup walks while keeping live parsing bounded to recent
  files.
- The append benchmark defines one operation as 32,768 realistic updates split
  across Claude, Codex, and Trae files. Running it with a 1,000-operation
  benchtime proves 32,768,000 updates through file IO, typed decoding, dedupe,
  and bucket aggregation.

## Acceptance Boundary

- Existing Claude, Codex, CodexL, and Trae process/session/project/role/token
  behavior remains semantically identical under focused parity tests.
- Process-only adapters require exact positive and negative command fixtures;
  discovery adapters additionally require positive, rejected-path, and pruning
  fixtures before their capability can be enabled.
- Filename-derived session hints are source rules owned by the matching process
  adapter. Session aggregation consumes the hint without switching on agent
  names.
- Foreground transcript discovery no longer enters Trae `*.artifacts` and does
  not visit date partitions older than the active cutoff.
- Process-only agents remain visible as process pressure without fabricated
  session or throughput evidence.
- The registry is the only tool-dispatch authority for migrated capabilities;
  old switches and fallback walkers are deleted.
- Benchmarks separately measure candidate discovery, transcript decoding, and
  live output-usage ingestion so improvements cannot be attributed to the wrong
  stage.
- `go test ./...`, race-sensitive adapter tests, locale validation, UI build,
  packaged-app smoke, and installed API smoke pass before closeout.

## Non-Goals

- Runtime-loaded plugins, reflection-based service containers, or a generic
  adapter configuration language.
- Claiming transcript or token support for an agent without verified local
  evidence.
- Replacing local evidence truth with cloud APIs or optional telemetry.
- Keeping the previous dispatch structure as a compatibility layer.

## Trajectory content adapters

Trajectory access is separate from metric evidence and requires the local content
preference and instance capability. The registry publishes its decoder slot;
source coverage additionally reports unsupported records and missing fields.

| Agent | Recorded trajectory shape | Supported projections | Remains unknown without additional evidence |
| --- | --- | --- | --- |
| Codex | rollout JSONL envelopes | Messages, visible reasoning, native calls/results, lifecycle records and summaries | Unrecorded actors, delivery, full model input and causal explanation |
| Claude | project JSONL messages and content blocks | Ordered text/thinking/tool blocks, separate native envelope/message IDs, summaries, explicit compaction and message usage | Approval from configuration alone, actor identity from protocol role |
| Trae | response envelopes; version 1 append history mutations | Recorded items, commit/turn/call IDs, visible reasoning and supported usage fields | History replacement as new execution, unsupported communication and world-state records |
| Grok | ACP `updates.jsonl` session updates | Text/thought chunks, calls/updates/results, recaps and per-turn usage observations | Separate diagnostic streams, unidentified senders, delegation and actual model-input membership |

Usage observations retain their scope and replacement semantics. Model breakdowns
are descriptive; they are never added again to their parent counters. Missing
counters remain absent. Unknown native records remain addressable evidence with
coverage gaps, rather than becoming guessed states or identities.
