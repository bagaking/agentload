<p align="center">
  <img src="docs/assets/brand/hero.jpg" alt="The Agent Load porter: a cream-white robot with a glowing screen visor and chrome joints, carrying a backpack of lit cubes across a stage while more cubes holding a terminal, a document and a lightbulb float past" width="100%">
</p>

<h1 align="center">Agent Load</h1>

<p align="center">
  <b>Hauling load — and knowledge.</b><br>
  搬运负载，也搬运知识。
</p>

<p align="center">
  <a href="https://github.com/bagaking/agentload/actions/workflows/ci.yml"><img src="https://github.com/bagaking/agentload/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-7c5cff.svg" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/platform-macOS-1d1a26.svg" alt="Platform: macOS">
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/bagaking/agentload" alt="Go version"></a>
</p>

<p align="center">
  A local macOS menu bar companion for AI coding agents.<br>
  It watches how hard your agents work, and keeps what that work carried within reach.
</p>

---

## What "Load" means

The *Load* in Agent Load has two meanings, and the app watches both.

**Load as workload (负载).** How busy your agents are right now: recent
movement, known sessions, process pressure, CPU, memory and output tokens per
second. Agent Load tracks visible local AI processes, maps them to sessions
when local evidence exists, and says so plainly when a reading is missing or
partial.

**Load as cargo (货物).** What the work carries. Every agent session leaves a
trail of commands, files, decisions and verified fixes. Agent Load indexes
that trail locally, so you and your agents can search it, reread the evidence
and carry it into the next task. Knowledge is cargo too.

That is why the mascot is a porter: a robot carrying a stack of glowing cubes,
and each cube is a piece of cargo — a command, a document, an idea.

## Meet the porter

The porter in the popover is not decoration. Its pose reports the current
snapshot, using the same numbers as the readouts beside it.

<table>
  <tr>
    <td align="center" width="20%"><img src="docs/assets/brand/porter-work.jpg" alt="Porter walking with its cube backpack, smiling visor" width="132"><br><b>Moving cargo</b><br><sub>Sessions with recent movement</sub></td>
    <td align="center" width="20%"><img src="docs/assets/brand/porter-review.jpg" alt="Porter waving, exclamation mark on its visor" width="132"><br><b>May need you</b><br><sub>A main session recently stopped and may be waiting for you</sub></td>
    <td align="center" width="20%"><img src="docs/assets/brand/porter-idle.jpg" alt="Porter sitting on its cubes, sleeping z on its visor" width="132"><br><b>Resting</b><br><sub>No recent movement</sub></td>
    <td align="center" width="20%"><img src="docs/assets/brand/porter-scan.jpg" alt="Porter scanning a cube with a beam from its visor" width="132"><br><b>Taking stock</b><br><sub>First evidence scan in progress</sub></td>
    <td align="center" width="20%"><img src="docs/assets/brand/porter-gap.jpg" alt="Porter in haze, question mark on its visor" width="132"><br><b>Out of date</b><br><sub>Refresh failed; readings are from the last snapshot</sub></td>
  </tr>
</table>

## Local by design

Agent Load runs entirely on your Mac. Its server listens only on loopback,
and it does not upload activity data, transcript contents, session
identifiers, process commands, token totals or project names. Reading the
content of past sessions is a separate opt-in that you can turn off again at
any time. See the [local observation privacy notes](docs/privacy-local-observation.md).

## Install

Agent Load is built from source for now.

Requirements:

- macOS with the Xcode Command Line Tools (`xcode-select --install`); the app
  links Cocoa and WebKit through cgo
- Go 1.26.10 or later
- Node.js 22.12 or later (for UI builds and tests)

```sh
git clone https://github.com/bagaking/agentload.git
cd agentload
./build_macos_app.sh
open "dist/Agent Load.app"
```

Agent Load appears in the menu bar as a small three-bar icon with a count
such as `2A 5S` (sessions with recent movement, known sessions); click it to
open the popover. The **Live** view opens on projects. Select a readout to
see the moving sessions, all known sessions, the output rate chart or the
sessions that need review. Keys 1–6 switch views. Click the observation time
to refresh once or the interval below it to choose a schedule.

To run without building a bundle, use `go run .`. The app listens on
`127.0.0.1:8642` by default and falls back to a random local port when that
address is busy.

## Read traces in the workbench

<p align="center">
  <img src="docs/assets/screenshots/workbench-traces.jpg" alt="The trace and knowledge workbench: a list of recent traces on the left, the selected trace's steps in the middle with tool calls and their error results, and an inspector on the right showing the selected tool call's arguments and source facts" width="100%">
</p>

The ↗ button in the popover opens the trace and knowledge workbench in your
browser. With local content access enabled, the workbench opens the first
result unless a link selects a specific trace or step. Switch tabs and return
to the same query and step. Read a trace in order, from messages to calls with
their results, and errors. Filter to tools or errors, select a step to see
its full arguments, the omissions in the bounded view and its source facts,
and read the raw record behind it. The Session and Relations tabs show what
the session recorded and how its steps connect. The Knowledge tab lists
knowledge records and entities, and every one of them opens the trace step it
came from. The Live tab holds the full live load report.

Every view is a local link, for example
`/dashboard?tab=traces&trace=<session id>&event=<step id>`, and reading a trace
in the popover's Knowledge view offers **Open in workbench** to continue
there.

## Find past agent work

Open **Knowledge** in the popover and explicitly enable content access. Search
an ordinary word such as `Proxy`, or use `tool:exec_command` or
`skill:proxy-debugger`. Select a matching passage to read its surrounding
execution; Context, local knowledge records, and a scoped relationship graph
are available when needed. Results come from local source logs, and the UI
shows when historical indexing is still incomplete.

The same executable also provides a CLI while the app is running. After a
local app build, for example:

```sh
./dist/"Agent Load.app"/Contents/MacOS/agentload traj access on
./dist/"Agent Load.app"/Contents/MacOS/agentload traj query sessions --text Proxy --format json
./dist/"Agent Load.app"/Contents/MacOS/agentload traj query events --tool exec_command --format json
./dist/"Agent Load.app"/Contents/MacOS/agentload traj get EVENT_ID --around 3 --raw --format json
./dist/"Agent Load.app"/Contents/MacOS/agentload traj access off
```

Use an `EVENT_ID` returned by the query. Content access is local and can be
turned off again; queries, evidence reads, and annotations require it. See the
[knowledge workflow](docs/trajectory-product-scenario.md) and
[API reference](docs/api-reference.md) for selectors, pagination, and watch.

Coding agents can check past sessions before they act and record what they
verified afterwards. `traj recall` gives one brief of matching sessions in the
current project plus related knowledge records, and `--skill` prints or
installs the agent skill that describes this loop:

```sh
./dist/"Agent Load.app"/Contents/MacOS/agentload traj recall "proxy timeout" --workspace .
./dist/"Agent Load.app"/Contents/MacOS/agentload --skill --dir ~/.claude/skills
```

## Configuration

Environment variables:

- `AGENTLOAD_LISTEN_ADDR`: dashboard listen address.
- `AGENTLOAD_HISTORY_FILE`: JSONL history file path.
- `AGENTLOAD_CLAUDE_DIRS`: path-list of Claude config roots.
- `AGENTLOAD_CODEX_DIRS`: path-list of Codex config roots.
- `AGENTLOAD_TRAE_DIRS`: path-list of Trae config roots.
- `AGENTLOAD_GROK_DIRS`, `AGENTLOAD_GEMINI_DIRS`, `AGENTLOAD_OPENCODE_DIRS`,
  `AGENTLOAD_CURSOR_DIRS`, `AGENTLOAD_HERMES_DIRS`, `AGENTLOAD_OPENCLAW_DIRS`,
  `AGENTLOAD_PI_DIRS`: path-lists of the other agents' roots. The defaults are
  `~/.grok`, `~/.gemini`, `~/.local/share/opencode`, `~/.cursor`, `~/.hermes`,
  `~/.openclaw` and `~/.pi`.

When the `AGENTLOAD_*_DIRS` variables are unset, the tool-native fallbacks
`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `TRAE_CLI_HOME`, and `GROK_HOME` are honored
before the default home-directory roots.

CLI flags (defaults come from the environment and built-in config):

- `-listen`: listen address.
- `-idle-gap`: idle gap for active burst segmentation.
- `-min-interval`: minimum interval for zero-length spans.
- `-lookback`: historic lookback window.
- `-cache-ttl`: transcript scan cache ttl.
- `-refresh-interval`: background refresh interval.
- `-history-file`: local JSONL history file.

Background refresh defaults to every 5 minutes; non-zero intervals below the
30-second minimum are clamped up to 30 seconds.

## Documentation

- [Docs index](docs/README.md)
- [Architecture](docs/architecture.md)
- [API reference](docs/api-reference.md)
- [Metric semantics](docs/agent-load-metric-semantics.md)
- [UI design system](docs/agent-load-ui-design-system.md)

- [Apple distribution readiness](docs/apple-distribution-readiness.md)
- [App Store positioning](docs/app-store-positioning.md)

## Development

```sh
npm ci --prefix ui            # install the locked UI toolchain
scripts/quality_gate.sh       # locales, UI and verifier tests, UI build, Go vet and tests
./build_macos_app.sh          # build dist/Agent Load.app
```

The UI lives in `ui/src`, and its build in `ui/dist` is committed because the
Go binary embeds it. Rebuild and commit `ui/dist` with every UI change; CI
fails when it does not match the source.

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md)
first, especially the data-truth rules: a UI change must not change what a
metric means or hide a sampling gap. Report security issues privately as
described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE) © bagaking
