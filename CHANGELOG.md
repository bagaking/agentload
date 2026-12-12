# Changelog

All notable changes to Agent Load are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Agent Load has no
versioned releases yet; until the first release, changes are listed under
Unreleased relative to the `agentload-2026.09.22-baseline` tag.

## [Unreleased]

### Added

- Trace and knowledge workbench at `/dashboard`, opened with ↗ from the
  popover. Traces: search, agent filters, a paged step timeline with
  message/tool/error filters, and an inspector for each step's text, tool
  arguments, omissions, source facts and raw record, plus the session's
  knowledge, progress, context and relation graph. Knowledge: records and
  entities that open the trace step they came from. Live: the live load
  report. Every view is a shareable local link.
- "Open in workbench" from a trace in the popover Knowledge view.
- Brand stage: the porter mascot, whose pose reports the current snapshot,
  and a compact popover hero with four readouts.
- `traj recall` for a project-scoped brief of past sessions and related
  knowledge, and `--skill` to print or install the agent skill for it.
- Local source-backed search with recovery for past sessions.
- Diagnostics: situation map, loss ledger, evolution insights with baselines,
  self resource usage and storage drill-down.
- Cold-scan progress in the popover.
- Cursor support from its local agent transcripts: Cursor sessions and
  subagents show by project in the live view, last activity comes from the
  file modification time and the minute-precision time of each user turn, and
  the trace workbench and knowledge library open Cursor conversations.
  Throughput and step durations are marked unavailable because Cursor records
  no token counts or step times. Cursor writes transcripts in batches, so its
  last activity can lag, and an idle Cursor session is never flagged as
  needing you. Cursor rows use the installed Cursor app's icon, or a text
  badge when it is not installed. Set `AGENTLOAD_CURSOR_DIRS` to read a
  different Cursor directory.
- MIT license, contributing guide, security policy, CI on macOS and
  Dependabot.

### Changed

- One violet-tinted graphite (dark) and pearl (light) palette across every
  popover page and the workbench; data values keep their semantic colors.
- UI dependencies are pinned to locked versions instead of `latest`, and the
  build installs them with `npm ci`.
- The TypeScript build rejects unused locals and parameters.
- The UI builds with React 19.3, Vite 8, TypeScript 7 and Tailwind CSS 4
  through its Vite plugin. Lightning CSS adds the vendor prefixes, so PostCSS
  and Autoprefixer are no longer dependencies.
- Building requires Go 1.26.10 and Node.js 22.12 or later. Older Go 1.26
  releases carry standard library vulnerabilities that the local HTTP server
  and CLI reach. Go modules are on their latest releases, including the
  SQLite driver, bbolt and go-json.
- CI runs on macOS 26 with the current stable Go and the Node.js LTS.

### Fixed

- Session knowledge in the workbench no longer stays on "Loading…", and
  progress or context read failures show an error instead of an empty
  section.
- Omission codes from trajectory reads show as plain-language explanations.
- A project whose agents record no token counts shows its throughput as
  unavailable (—) instead of 0.
- When a snapshot request is cancelled or outlives its deadline during a scan,
  the popover no longer stays on "first evidence scan in progress" for the
  rest of the refresh slot after the scan completes.
- The native popover covers WebKit until the page shell has painted.
- Source audits and archive catalog maintenance no longer repeat full scans
  or loop on retries; completed audits stay idempotent.
- Stale sessions are no longer reported as missing evidence.
