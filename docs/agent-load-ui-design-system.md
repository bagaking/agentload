---
title: Agent Load UI Design System
sop:
  - When changing `ui/src`, preserve the popover/dashboard split and keep Project / Sessions / Processes available as navigation, not as the only visual shell.
  - Keep visual tokens aligned with the console design language: dark material surfaces, blue primary accent, green/yellow/red semantic states, compact bands, and dense evidence panes.
  - Before committing UI changes, run `node scripts/validate_locales.js` and `go test ./...`.
  - When review feedback reveals a missing durable UI rule, update this design system in the same change.
---

# Agent Load UI Design System

## 诊断中的自身占用

自身占用位于诊断第一屏：四个紧凑读数展示 CPU、RSS、运行数据、卷余量。
按功能和具体文件的空间明细默认折叠，展开后按占用排序；同一位置显示
采样时间、已分配和逻辑长度。零字节明确显示零，未知显示不可用。
自身监控也是明细的一项，显示实际采样耗时和零新增持久化数据。共享进程
的功能 CPU/RSS 无法独立测量时只作一次简短说明，不复制一屏未知值。

Agent Load is an operator console, not a generic dashboard or landing page.
The UI should feel like a local developer console for inspecting machine-local
agent evidence.

Data truth is the first design constraint. The interface may improve density,
hierarchy, and visual craft, but it must not alter metric meaning or make
separate semantic families look equivalent. Header numbers, project rows, trend
charts, hover panels, and detail inspectors must agree through the metric
semantic layer before visual polish is accepted.

## Required Structure

- The dashboard is the trace and knowledge workbench described below. Its
  masthead carries the brand, the Traces / Knowledge / Live tabs, one status
  line, the loopback/no-upload mark, and language and theme controls. The
  popover replaces it with the brand hero described under Brand stage. Popover
  refresh time and cadence stay in the footer.
- The popover opens on Live (`online`) and shows projects first. Its scope
  control switches between projects, known sessions, recent movement and
  review. A readout opens the corresponding session list or throughput
  chart. Keep the full scope reachable even when the count is zero.
- Activity and Throughput hold the historical charts. System separates
  machine resources from agent process evidence. Knowledge opens local
  records with consent. Diagnostics exposes collection gaps, capability,
  prediction limits and safe export.
- popover language control remains visible in compact mode; locale switching is
  a first-class operator control, not a dashboard-only setting. Direct links may
  specify `?lang=`, and the page-level `lang` attribute should use the resolved
  locale rather than a generic fallback.
- Compact rows and dashboard readouts must localize visible enum values such as
  confidence, freshness, mapping method, thread source, and agent role. Raw API
  tokens may remain in evidence/log contexts, but scan rows should not expose
  values such as `high` or `transcript_path` when a locale label exists.
- Compact popover chrome should not spend primary horizontal space on the full
  loopback address; keep local-only status available through a small status mark,
  tooltip, or detail surface.
- The workbench Live tab holds the live load report: a compact report
  masthead, front status, evidence column, project/session atlas, calibration
  rail, age rail, confidence grid, process ledger, and trend suite.
- The Live tab uses document-level scrolling as a full report surface. Do not
  lock it to a single viewport or hide lower audit bands behind nested panel
  scroll. The Traces and Knowledge tabs are the exception: they fill the
  viewport with independently scrolling columns, because the timeline pages
  in more steps as the reader scrolls.
- Project / Sessions / Processes navigation remains available as a dense
  inspector band for focused lookup
- Inspector navigation lists may start compact, but capped Project / Sessions /
  Processes results must expose an open/close overflow control so focused
  lookup never silently drops reachable observations.
- main/detail panes may show result-style headers and evidence text, but should
  not dominate the first dashboard viewport
- The Live report masthead is titled "Live load". It shows current observation
  state, generated time and refresh cadence without becoming a marketing hero
  or pushing runtime evidence below the fold. The brand belongs to the
  workbench masthead above it, and refresh stays in the report footer.
- Snapshot load or refresh failures must appear in the active surface as a
  compact warning banner. The top bar status chip is useful ambient state, but
  it is not enough for dashboard or popover error recovery.

## Visual Rules

### Trajectory knowledge view

- The Popover knowledge view demonstrates entity search, a bounded relationship
  graph, scoped experience details and source-evidence reading. Its target
  workflow lives in [Trajectory product scenario](trajectory-product-scenario.md).
- Production knowledge results come from the local trajectory service. Missing
  sources show an empty result or coverage gap; fictional examples never fill
  that state. Any isolated prototype samples carry sample-data identity and
  remain separate from live metrics.
- The first screen leads with search and past episodes, showing the recorded
  outcome in plain language. Group query hits by source episode, not entity
  taxonomy. Query syntax help is optional; conditions still work in the search.
- Search has one explicit submit action. Typing and incomplete backfill must
  not start an endless sequence of requests. Waiting shows elapsed time and a
  cancel action; a timed-out request shows a retry action without implying no
  matches. Rows show the task title, highlighted source excerpt and a visible
  action to read surrounding messages. Counts of displayed references are not
  useful primary search metadata.
- Keep the first highlighted match near the start of the excerpt so it remains
  visible within a two-line preview at Popover width. Keyboard hints must retain
  contrast in both themes, including inside the primary search button.
- Keep knowledge search compact: the search hint and advanced-filter disclosure
  share one row, and the context-reading action sits beside the result title.
  Result metadata takes a separate row only when it contains recorded facts.
  Reduce chrome and spacing while preserving readable two-line source excerpts.
- Knowledge typography uses a compact hierarchy: 11px source excerpts, 11.5px
  session titles and 9.5–10px supporting labels. Excerpts carry the strongest
  reading contrast; Agent identity and navigation are secondary context.
- Long execution text starts with six visible lines and an explicit in-place
  expand/collapse control. Non-hit unknown/usage records with no text or tool
  arguments may fold in contiguous groups; show their count, preserve source
  order and keep each raw-record action reachable. Matched records stay visible.
  Presentation folding never changes source facts or reading coverage.
- Result rows support Up/Down navigation and Enter to read context. Unknown
  totals stay unknown, and a denser page does not increase query work implicitly.
- Detail summaries disclose long record text on demand. Failed page requests
  clear the result surface and offer an explicit retry; expired source references
  must not remain styled as current actionable results.
- Episode details have one navigation group: details, execution and relations.
  Source lines and event IDs are disclosed in execution. Keep evidence coverage
  and validation limits readable in details.
- A local graph keeps selection and readable labeled relations stable. Observed
  and candidate relationships use both visual and text distinctions; uncertain
  model-input membership remains unknown.
- Selecting an experience opens its scope, evidence and missing validation.
  Returning from evidence preserves the selected object and graph context.
- The knowledge entry follows system and immediately precedes diagnostics
  in popover navigation.
  The relationship graph opens on demand after selecting an episode.
- The graph module loads on demand and stops consuming resources when absent.
  Stable bounded layouts support compact reading without continuous simulation.

### Trace and knowledge workbench

- The popover opens the workbench for reading traces, browsing the knowledge
  library or inspecting the full load report. Traces comes first. Once the
  user has enabled and authorized content access, open the first result
  when there is no selected trace. A deep link takes precedence. Live remains
  reachable with content access off. Remove protected content when access
  is revoked or can no longer be verified.
- The masthead combines the porter, wordmark, three tabs (keys 1–3), the
  same status as the popover, local-only indicator, language and theme.
- `/dashboard?tab=traces|knowledge|live&trace=<session id>&event=<step id>&q=<query>`
  represents the current view. Each tab remembers its last route. Back and
  Forward restore the search and selection. A valid step identifies its
  session. The local access token arrives in the fragment and is removed
  from the address bar. Keep it out of links and queries.
- Popover deep link: while reading a trace, the popover knowledge view offers
  "Open in workbench", which opens the same trace at the selected step. The
  native host forwards only `tab`, `trace`, `event` and `q`, 1–512 characters
  each.
- Traces tab, three columns:
  - Rail: search with the same query syntax as the popover (`/` focuses,
    Escape clears), agent chips, recent or matching traces with agent, step
    count and last action, and index progress while indexing runs.
  - Timeline: recorded steps in source order, grouped by turn. A row shows
    time, a lane glyph (user, assistant, tool call, tool result, reasoning,
    other; told apart by shape, not only color), title, kind, outcome and a
    bounded excerpt. Tool results sit indented under their call. The All /
    Messages / Tools / Errors filters and find-in-loaded only narrow what is
    shown, and the count says "x of y loaded steps" so a filter never reads as
    the whole trace. Long traces get a clickable minimap.
  - Paging: the timeline reads windows from the trajectory service as the
    reader nears an edge, or on an explicit Load earlier / later. Prepending
    keeps the scroll position; automatic paging never moves the selection
    back into view or scrolls the enclosing page. Narrow layouts keep a
    bounded timeline viewport. The boundaries say Start of trace and
    Latest recorded step. The page holds at most 1,200 steps; past that it
    says so and points to search for steps further away.
    When a growing trace exceeds its earlier listed step count, show only the
    loaded count until a current total is known.
  - Inspector, with Step / Session / Relations tabs. Step shows the bounded
    text, tool name, call id and formatted arguments, a jump between a call
    and its result, every omission (in plain language where a label exists), and source facts (step
    id, source file and line, bytes, native type) with copy actions for the id
    and the `agentload traj get` command. It also reads the raw record in
    chunks, up to 256 KB on the page, and formats it as JSON once complete.
    Session shows session facts, tools, the session's knowledge records,
    recorded progress and context boundaries. Relations shows the bounded
    relation graph; picking a step node jumps to that step.
- Knowledge tab: Records (observation, needs validation, scoped verification,
  counterexample; active or withdrawn) and Entities (tool, skill, path, term,
  version). A record or entity opens its details. "Open in trace" jumps to the
  first source step, and every source link in the details does the same.
- Live tab: the live load report under the workbench masthead.
- Data truth: the workbench reads only `traj.query` and `traj.get` and
  computes no new metrics. Excerpts stay marked as excerpts. Omissions,
  coverage gaps, stale sources and failed reads appear in place with a retry,
  never as an empty result, and each inspector section reports its own read
  failure.
- Search and paging belong to the current query and filter selection. Changing
  either cancels its earlier requests; late responses cannot join the new
  result list. Loading is explicit and cancellable, failed pages clear their
  result list, and Retry starts a fresh query without changing its filters.
- Keyboard: 1/2/3 switch tabs, ↑/↓ or j/k move between steps, Home/End jump to
  the loaded edges, and `/` focuses search.

### Brand stage

- Brand meaning: the Load in Agent Load is both 负载 (workload) and 货物
  (cargo). The cargo is knowledge: commands, files, decisions and verified
  fixes left by agent work. Tagline: "搬运负载，也搬运知识" /
  "Hauling load — and knowledge".
- Brand image: an original porter robot, the way a designer-toy (潮玩)
  character is original. It has a cream-white soft-vinyl body, chrome joints,
  a screen-face visor, and a backpack stack of glowing cubes, the cargo. Do
  not borrow features from existing characters.
- Brand look: a post-modern metallic finish, like a big DJ show (后现代金属质感、
  大型 DJ 现场), made premium through restraint, like high-end audio gear.
- The brand is carried by big blocks (大块面), not a swapped icon. The popover
  hero is one dark stage block in both themes, like a poster or a stage
  backdrop: violet stage light pooling behind the mascot, a few angled light
  planes, and a thin violet-magenta rim light along its bottom edge. The top
  must not take too much space (顶部占的空间不能太多): the block stays compact,
  about a fifth of the popover height, so the data below keeps the room. The rest
  of the popover keeps the base graphite (dark) or pearl (light) material, so
  the brand stays concentrated in the hero instead of tinting every panel.
- Brand colors are violet and magenta plus chrome, and they are used only on
  brand surfaces: the wordmark, the stage light and the navigation fader.
  Data values keep the semantic colors (green for movement, blue for
  review/accent, amber for running, red for error) and never take a brand
  color.
- Hero composition: a one-line poster wordmark (AGENT in chrome, LOAD in
  violet; the tagline is its tooltip) over one status line on the left; the
  mascot feathered into the stage light, head and cargo above the deck and
  body standing behind it; the language, theme and close controls as a quiet
  row in the top-right corner. Below them, across the block, is one recessed glass display,
  like a DJ deck screen, holding four readouts split by hairlines: recent
  movement, known sessions, output tokens per second, and main sessions that
  may need the user (`needs_review`). Each readout uses the same
  semantic-layer function and term definition as every other surface, and no
  other surface in the popover repeats these values.
- The mascot pose is a projection of the snapshot, never a new judgement.
  Priority:
  1. Scanning: sampling is pending. If an older complete snapshot exists, identify it as the source of the displayed readings.
  2. Out of date: no snapshot and no pending scan, or the latest refresh
     failed. The status line says the readings come from the last snapshot.
  3. May need you: `needs_review` is greater than zero.
  4. Moving cargo: recent movement is greater than zero.
  5. Resting: none of the above.
- Motion is one-shot: a stage-light sweep when the popover is shown, a bounce
  when the pose changes, and a short pop when a value changes. Nothing loops
  while the popover is idle, and reduced-motion preferences turn all of these
  off.

### Shared visual rules

- Native Popover startup and reopen show an opaque surface in the selected
  theme until the embedded page has rendered its shell. Only clipped corners
  may remain transparent; an unpainted WebKit surface must not be exposed.
  Shell readiness is separate from meaningful data readiness: loading and
  error controls remain visible, and revealing the shell does not certify
  snapshot completeness or first-paint performance.
- Prefer flat material surfaces over nested card stacks.
- Keep padding tight enough for repeated operational use.
- Use thin separators and depth changes; avoid heavy line-box scaffolding and
  oversized framed logs.
- Popover first-viewport status areas should not stack multiple visible frames.
  The hero glass display is the only framed element. Runtime summary and scan readouts
  below them use the stage material, subtle separators and state color, without
  their own strong borders.
- Metric clusters should avoid unexplained decorative spines, dots, or rails.
  If activity needs visual atmosphere, use a faint background motion layer whose
  color follows the active state while leaving the data and labels unobstructed.
- Ban the narrow horizontal two-strip metric pattern: oversized values in one
  strip followed by colored calibration bars, repeated rails, or per-number
  status treatments. In constrained surfaces, use one unframed row-based
  readout with aligned label, value, and evidence detail columns. A scale is
  allowed only when it has an explicit unit and a real comparison task; it must
  not be decorative chrome.
- Put the observation state in the hero and the observation time in the
  footer. The timestamp requests a refresh. The adjacent menu lists all
  intervals, marks the current choice and lets Escape return focus. Keep the
  dashboard launch accessible by name. Protect the time and menu at every
  supported locale. Reserve scan details for the evidence panel.
- Compact explanatory rows should avoid decorative icons when the label and
  adjacent controls already identify the row. Compact scan readouts should stay
  on one row whenever the available width can hold the observed fields.
- Favor scan-line density for audit lists. Primary rows should expose only the
  fields needed to understand global state; secondary identifiers such as full
  local addresses, long paths, and verbose evidence belong in tooltips, detail
  panes, or disclosure surfaces.
- Hover inspectors are cursor-proximate readouts, not detail panels. Keep them
  narrow, shallow, and content-dense; use compact metric grids and one- or
  two-line token chips so the reader can continue scanning adjacent rows while
  the inspector is visible.
- Dashboard process ledgers may keep a compact initial row window, but any cap
  must expose the hidden count through an open/close overflow control; observed
  process totals must never imply a fuller table than the operator can reach.
- Process counts are PID concurrency, not session concurrency. UI labels and
  detail text should make unmapped process contribution visible so a high
  process number is not mistaken for confirmed session load.
- Primary workload readouts must not treat raw PID concurrency as an active
  agent count. First-level status should emphasize recent local-log movement,
  known sessions, and the PID match rate. Avoid vague judgment labels such as
  "mapping health"; the visible label should state that the percentage is the
  share of visible PIDs matched back to sessions. Raw process totals belong in
  a diagnostic pressure strip or process ledger using a formula such as
  `PID = matched to sessions + unmatched`.
- Compact popover online and trend views should not carry a full process ledger
  or whole-machine resource dashboard. Online may show a short, directly
  visible process-evidence list when current PID presence is part of the user's
  question, while detailed process diagnostics and system CPU, memory, and
  network fluctuation remain in the system view. Keep workload evidence and
  machine pressure visually and semantically separate.
- Diagnostics is the only compact page for anomaly/forecast signals and export.
  Do not duplicate these controls into Trend or System. Trend may link runtime
  drilldowns to persisted samples; System may show current process evidence; the
  Diagnostics page explains whether the evidence is complete enough to trust.
- Diagnostics must read as a fact-check and local evidence inspection surface,
  not an AI report, generic health dashboard, or card pile. Put observed
  evidence quality first, keep forecasting explicitly unavailable unless a real
  model exists, and express every priority row as plain user-facing
  issue/evidence/source/next-check language. Backend diagnostic keys may appear
  only as hidden titles or export evidence; visible source badges should prefer
  localized source names over raw codes such as parser or risk ids.
- Diagnostics layout should use a small set of reusable planes: a situation map,
  a fixed loss ledger, an optimization experiment queue, the priority checks and
  evidence-chain map, and a safe-export boundary. The loss ledger keeps current
  value, evidence family, scope, freshness, state, source, and next check in
  the same row. Avoid one-off diagnostic cards that repeat the same visual frame
  or make the page feel generated rather than deliberately instrumented.
- Compact diagnostics must preserve first-screen audit density. The evidence
  strip should stay horizontal in the popover whenever labels and numbers can
  still fit; move explanatory badges into the heading or table chrome instead
  of letting one badge force metric cards into a tall stacked layout.
- Compact popover tab panels share one content rhythm. Online, trend, and
  system views should use the same first-level side inset, top/bottom padding,
  section gap, heading scale, and secondary text scale; individual charts,
  resource meters, and ledger rows may specialize internally, but the content
  plane under the tab switch must not jump between tabs. Align this rhythm to
  the tightest usable inset and available-width fill; do not make tabs match by
  adding a new bulky wrapper padding around every view.
- Compact popover trend view combines active sessions, known sessions, and
  visible PIDs in one clearly labeled count chart. They share a time plane, not
  a semantic family: session lines retain transcript-derived samples and the
  PID line retains persisted runtime samples. Process composition remains a
  process-series drilldown, throughput remains a separate project-separated TPS
  river, and neither may be folded into the project heatmap. The heatmap must
  keep enough area to read project proportions.
- Compact system view should use metric-appropriate components instead of one
  repeated card form: CPU may use a gauge with load/uptime, memory and disk use
  capacity rails, network foregrounds inbound/outbound throughput with local
  packet issue counters, and Agent process load uses process-oriented rows.
  Process rows in the system view should show project attribution directly so
  high CPU or memory can be traced without expansion.
- Compact system resource color must be metric-state driven. Capacity rails,
  CPU gauges, and throughput bars should derive fill, track, glow, and tile
  wash from the same semantic pressure color for that metric. Avoid neutral
  gray tracks, dirty yellow-blue blends, and decorative grids that make light
  mode look muddy or imply an unrelated scale.
- System resource selectors must read as one unframed telemetry plane, not a
  repeated card stack. The first read is an equal three-value headline strip;
  capacity, network, thermal, and Agent process evidence follow as icon-led
  rows separated only by hairlines. The selected inspector stays compact by
  default with only its trend visible; a discrete disclosure reveals exact fact
  rails, source, and scope. Its trend is limited to samples observed while the
  panel is open. Keep whole-machine readings separate from the per-PID process
  ledger.
- Thermal pressure may appear when the public macOS API supplies it, but its
  label must not imply a temperature. Show exact temperature and fan RPM as
  unavailable rather than inferring either value from load.
- System resource labels and metadata remain audit text, not decoration. Keep
  them small but readable, with stable line height and no clipping; if a metric
  card compresses, wrap or reduce secondary metadata before cropping the
  primary label or value.
- Compact system process rows should use a two-line diagnostic structure. The
  first line carries tool/process identity and project attribution without
  losing the names; the second line carries PID, host app, CPU, memory, and I/O
  rate. Tool or host icons should identify the process before the text.
  The second line should be fixed metric rails, not a prose sentence, so disk
  read/write values cannot wrap into visually unrelated fragments.
- The combined session/process chart should use low-noise curves with a stable
  legend for `active sessions`, `known sessions`, and `visible PIDs`. Never call
  the session lines "records": they count sessions, not transcript entries.
- Unmatched or unmapped processes still count for diagnostics, coverage, trend
  risk, and process ledgers, but they must not be counted as active agents or
  confirmed workload until they are mapped back to local session evidence.
- Tool process recognition should use explicit executable aliases for known
  local agents and avoid broad prefix matches that pull in unrelated commands.
  When a tool has multiple launchers, keep the alias set covered by backend
  tests before changing chart or ledger copy.
- Compact project rows should expose role mix, active/all session totals,
  process count, and observed tool coverage before expansion. Expansion is for
  relationship inspection, not the first moment when distribution becomes
  visible.
- Human-review cues must be visually distinct from active work. Use blue
  micro-badges only for main conversations whose local freshness evidence is
  idle/waiting; do not remind on subagents, unknown-role rows, stale sessions,
  or unmapped process-only rows, and do not reuse the green active indicator for
  this state.
- Compact project rows should not compress repeated counts into tiny matrix
  walls. When role/session/process numbers become dense, group them into a few
  readable ledger chips, use modest row breathing room, and add subtle tonal
  rhythm instead of adding more grid labels.
- Compact project ledgers should read as aligned scan rows, not rows of
  button-like metric blocks. Use fixed columns, one-pixel dividers, faint
  alternating planes, and restrained state color so row separation is legible
  without making the list look chunky.
- Project expansion must be a vertical disclosure only. Expanded session trees
  must stay inside the same ledger width as collapsed rows; set explicit
  shrink boundaries on row, head, tree, branch, lineage summary, and
  session-line grids so session evidence, relationship summaries, or resource
  columns cannot widen the popover list.
- Compact project-row backgrounds may vary by tone, but their leading and
  trailing edges must stay on the same grid. Do not stagger row planes when the
  list is behaving like a ledger; rank, disclosure, project identity, tool
  coverage, and all large metric numerals must remain column-aligned.
  Background tint may indicate state, but the tint must fill the same row track
  instead of fading at different horizontal stops or ending behind the project
  label like a variable-width chip. Large row numerals must live in fixed
  tabular columns with shared right edges across every visible project row.
- When compact project/session rows start reading as a continuous text wall,
  restore rhythm with small vertical breathing room, alternating plane tones,
  and quieter metric surfaces before shrinking typography further. The target is
  still scan density, not card-like looseness.
- Project lists must not silently hide known projects. The compact popover
  should preserve the current project set, and any intentionally capped project
  list must expose a dense open/close overflow control with the hidden count.
- Expanded project rows must keep sessions in a compact tree outline. Avoid
  block-level evidence stacks inside the popover; global audit should not
  require scrolling past full evidence cards to understand parent/child session
  shape.
- The lineage summary shows role counts, linked branches and measured
  token coverage. Show process pressure once in the project row. Adding
  per-session PID counts would double count processes shared by sessions.
- Tree selection and disclosure state are separate. Selecting a project or
  session must not make it impossible to collapse the row, and overflow labels
  such as `more` counts must be interactive open/close controls instead of dead
  summary text.
  Compact previews that show `+n` or hidden-item counts must use the same
  open/close behavior, including process-to-session preview chips.
- Popover project rows must stay single-line when collapsed: reserve explicit
  columns for rank, disclosure, project identity, metrics, and tool coverage so
  tool badges never wrap into a second row. Expanded selection rails should be
  one-pixel guides offset from text, not thick bars over content.
- Compact project tool coverage must reserve enough right gutter for the visible
  icon/count pair. Do not use fade masks that make the final count look clipped.
- Compact popover project rows should spend width on role/process metrics before
  secondary identity metadata. Keep the left identity lane to rank, disclosure,
  and truncated project name; move unavailable ages or other low-value metadata
  into hover/detail surfaces so right-side numerals never collide.
- Compact project resource readouts should be independent from the process-count
  numeral. Do not place CPU and memory as a long line inside the process cell;
  keep active, all, process, CPU, and memory on fixed tabular rails so the main
  counts stay readable and resource text cannot overlap the row's large
  numerals.
- Compact project movement counts must match the global recent-movement
  definition: transcript activity inside the active window. Do not fold mapped
  process evidence into the movement count; one visible process can map to many
  historical sessions, so process pressure belongs in the separate process,
  CPU, and memory rails.
- Expanded popover session rows should fit role, agent mark, host mark, short id,
  last activity age, process count, and confidence onto one scan line whenever
  the width allows it. Detail panels may carry longer evidence.
- Expanded project session rows should behave like a compact ledger. Keep age,
  PID pressure, and measured token total on fixed right-aligned rails so rows
  can be scanned vertically. The row may show only the compact token total;
  input/output/cache/reasoning splits belong in hover or detail inspectors.
- Session execution duration is an evidence detail, not a top-level concurrency
  metric. Expose transcript-derived observed span and active burst duration in
  session detail surfaces, and keep global header metrics focused on current
  fresh/session/PID concurrency.
- Row actions in compact session lists and dashboard session trees should attach
  to the identifier they act on. Copy controls belong inline with the session id,
  with hover/focus emphasis and reserved width, rather than as a separate grid
  item that can wrap.
  Treat the session id and copy affordance as one no-wrap identifier component;
  reveal the copy control on identifier hover/focus instead of letting it sit
  after metadata or fall to a second line.
- Dense inspector and rail search may display short ids or project labels, but
  the searchable index must still include the complete local object identity for
  sessions and processes. Compact presentation must not make audit lookup by
  full session id impossible.
- Use icons for tabs, commands, status, and metrics where they reduce text load.
- Core runtime terms such as fresh movement, sessions, processes, PID match
  rate, and scan state should expose short hover/focus explanations so dense
  operator views stay readable without adding permanent copy.
- Metric help affordances must be globally consistent. Explanatory labels use a
  quiet underline or similar text-native affordance instead of repeated question
  marks in circles; the label opens the same explanation on hover, focus, click,
  Enter, and Space. Labels without explanation should not use button semantics
  or look interactive.
- Metric help tooltips are global overlays, not card-local decorations. Render
  them above resource cards, charts, hover inspectors, and decorative meter
  layers so the explanation text is never cut through by sibling graphics or
  clipped by panel scroll containers.
- Dense project/session/process rows should use one deliberate hover detail
  surface at a time. Do not combine browser-native `title` tooltips with custom
  row hover cards inside the same ledger; nested rows must suppress parent hover
  details so project, session, and process explanations do not stack.
- Popover row hover details must render outside the scroll-clipped ledger as a
  single global cursor-following layer. Avoid row-local absolute popovers, but
  keep the detail spatially tied to the pointer with a short hide delay so
  moving across dense rows does not flash or stack competing panels. The global
  hover layer should offset sideways from the pointer and use only a small
  vertical nudge; do not default to placing it a full panel height above the
  cursor, because that breaks the perceived relationship between the row and
  its detail.
  In dense popovers, prefer a complete one-pixel outline, quiet corner light,
  and lightly translucent material over a strong single-side accent rail, which
  repeats too aggressively across project/session rows and blocks scan paths.
  The outline must remain a single visual pixel: do not stack border, outline,
  mask, and spread shadows into a thick rim. Keep tooltip radius small and
  internal padding tight so dense details read as editorial annotation rather
  than a floating card.
- Session hover details should be structured, not a single compressed sentence.
  Process resources must be labeled as process CPU and process memory, and token
  usage should appear as its own section with total/input/output/cache/reasoning
  values when available.
- Token usage surfaces must show provenance when available. Transcript-derived
  token usage is measured evidence; missing token usage is unavailable, not
  zero, and should remain distinct in hover panels, detail inspectors, and
  diagnostics.
- Hover inspector titles should be complete. Project or benchmark names may wrap
  across lines inside the tooltip; do not ellipsize the title itself. Keep
  secondary metadata compact or truncated instead.
- Dense explanation blocks should default to a compact lead sentence and expose
  full details through an accessible disclosure control instead of permanently
  occupying popover height.
- Trend selections should expose the selected time and compact numeric readout
  first. Longer interpretation and trust explanations belong behind an
  accessible disclosure control, especially in the popover.
- Shared trend inspectors should describe the selected bucket in user-facing
  language such as "selected window"; reserve stricter terms like "exact
  bucket" for chart hover or detail affordances where audit precision is the
  main task.
- Selected trend inspectors should express metric relationships instead of
  presenting unrelated readout tiles. Process selection should read like
  processes = mapped + unmatched with matched share as a status badge; session
  selection should keep active and known session counts visibly paired for the
  same selected window.
- Trend selection readout cells follow the same translucent instrument rule as
  compact metric cells. They should sit above the chart as light material
  overlays rather than opaque cards that compete with plotted values.
- Compact trend views should show all available lanes and the selected readout
  within the first reading pass. Do not repeat bulky selected-bucket cards under every
  lane; use one shared inspector strip and keep per-lane readouts inline with
  the lane header.
- Compact trend typography should match the denser current/status popover page:
  suite titles, lane titles, range controls, header readouts, and sample
  metadata stay compact so the chart plane remains the primary object.
- Trend point selection labels inside the chart are audit annotations, not
  passive axis ticks. Keep the selected bucket time and marker label visibly
  larger and higher contrast than ambient axis labels or lane header text.
- Trend selection must not visually move the plotted signal. The visible trend
  curve should be stable across selected buckets; the selected marker may snap
  to the chosen bucket's x position, but it must anchor the exact primary metric
  value for that bucket. If a smoothed contour is used for visual calm, the
  selected bead is the truth layer and the contour is only the reading plane.
- Compact trend lane readouts must label each numeric value. Avoid bare
  slash-separated numbers such as `3 / 6` without nearby metric names; use
  compact labels plus slightly larger tabular numerals. Prefer spacing and a
  faint one-pixel separator over a visible slash so the group reads as a flat
  instrument rather than formula text.
- Compact trend readouts should distinguish the plotted primary metric from
  context metrics. The primary value maps to the selected bead and gets the
  strongest numeric weight; context values such as sessions or matched share
  stay smaller and quieter so they are not mistaken for the plotted line.
- Trend lane headers and chart-local hover/readout overlays must not repeat the
  same selected-bucket absolute values. Put selected values in the combined
  legend. A chart tooltip may add audit value by showing each series' actual
  sample time, especially when transcript and runtime samples do not align.
- Selecting the visible-PID series may open a lightweight drilldown inside the
  combined count lane. It should not change the trend page layout or capture
  chart pointer events, and it should explain the selected process count using
  persisted trend semantics. Prefer Coding Agent tool distribution when the
  selected trend sample carries it, fall back to host-process distribution when
  available, and only use mapped/unmapped composition when no sampled
  distribution exists.
- Runtime trend drilldowns should stay subordinate to the chart. Prefer a
  header-integrated distribution strip over chart-covering floats; if a float is
  unavoidable, dock it near an edge, keep it translucent and shallow, and avoid
  covering the selected curve or crosshair. Distribution items should be
  content-sized inline clusters; keep icon, label, and value close together
  instead of stretching each item across equal-width columns.
- Compact trend readout separators should stay subordinate to the chart. Any
  vertical rail near the readout should be short, low-contrast, and one pixel
  wide so it does not compete with the selected trend marker.
- Trend charts should read as composed planes, not dense point clouds. Keep all
  samples interactive through invisible hit targets, but only render anchor and
  selected point marks by default; use smooth continuous strokes, quiet fills,
  and low-frequency grid rhythm so the operator sees the trend shape before the
  sampling mechanics.
- Trend chart rendering should separate audit precision from visual frequency.
  Keep raw sampled buckets available for pointer and keyboard selection, but draw
  the visible series from a reduced, softened path and collapse long-window
  time-of-day bands into a few broad planes so the chart does not fragment into
  sampling stripes. Secondary series are contextual ghosts; avoid giving them
  their own visible point marks unless the secondary metric is the selected
  object.
- If a trend still reads as visually fragmented, lower the visible anchor count
  before adding more styling. The primary contour should come from a smoothed
  low-frequency signal model, while exact bucket values stay in hit targets,
  header readouts, and the inspector. Avoid dashed ghost lines, dense anchor
  dots, or selected-bucket kinks that make the main plane look like raw sample
  mechanics.
- Trend charts should not compress count-based primary signals against
  percentage-based context metrics on a shared 0-100 scale. Scale mixed-unit
  series independently, keep the primary signal visually legible, and let the
  selected readout carry the exact mixed-unit values. Even when both series are
  counts, secondary context should not determine the primary line's vertical
  scale unless the interaction explicitly selects that secondary metric.
- Trend selection should use a soft band or other broad focus treatment before
  resorting to tiny dashed guides, dense point labels, or card-like callouts.
  In compact popover views, prefer the lane header and shared inspector for
  selected values so the chart plane stays continuous.
- When click precision is hard to audit, use a crosshair anchored at the exact
  selected bucket x/y position. The crosshair may replace the soft band in
  dense views, but it must not imply interpolated values between buckets.
- Professional chart interaction should come from a maintained chart component
  when the trend surface needs crosshair behavior, hover tracking, or canvas
  stability. Count and pressure lanes use the existing maintained area-series
  component; do not manufacture OHLC semantics from point samples.
- Output throughput uses a zero-baseline stacked area river with one layer per
  project, including `unassigned`. Horizontal positions follow the derived point
  timestamps inside the selected API range, including blank space where minute
  facts were not recorded. `1D / 3D / ...` changes only the horizontal domain;
  the separate `1m / 5m / 15m` segmented control changes only the rolling
  denominator. Do not center the stack like a decorative streamgraph, infer past
  project shares from the current snapshot, bridge missing coverage, or
  synthesize a layer for history without project partitions.
- The existing chart dependency has no stacked-area series. Keep the small
  throughput SVG local to the trend module and limited to stacking persisted
  project values, time-based hit testing, and selection; do not add a second
  chart framework or turn it into a generic chart abstraction.
- The throughput lane header must make the selected period readable at a glance
  as `MAX / P95 / AVG / CUR(<window>)`. The first three values summarize the full
  derived numeric series for that range before chart-point reduction; `CUR`
  names the selected rolling window and is current evidence rather than the last
  hovered point. Keep exact point inspection in chart hover and selection instead
  of replacing the period summary when the pointer moves.
- Current minute-derived options are the default family, with `5m` selected
  initially. Versioned legacy rolling-rate series may appear as visibly labeled
  legacy options, but the UI must never select one as a fallback when a current
  series is empty and must never show `CUR` for legacy evidence.
- Trend chart hover must expose local observation meaning, not implementation
  or library provenance. Browser `title` text and tooltip-like affordances on
  the plot plane should show selected bucket time, primary metric, context
  metrics, and bucket movement. Do not let attribution, package names, bundle
  names, or generic "powered by" copy occupy the chart hover path.
- JavaScript-heavy tab bodies should be split at page ownership boundaries.
  Trend visualizations, diagnostics, and other non-default surfaces may lazy
  load behind their tab shell so the online popover remains quick to open; the
  loading fallback must be compact and must not look like missing evidence.
- Trend hover floats are part of the chart control layer, not content cards.
  They must render above the chart canvas and adjacent lane surfaces without
  clipping, keep to a compact two-row information shape, and use light material
  accents rather than bulky opaque panels.
- Sparse trend windows should still read as one composed signal plane. Do not
  split the visible primary series into many short disconnected strokes during
  ordinary low-sample periods; keep bucket precision in hit targets, axis labels,
  and selected readouts instead of shattering the chart silhouette.
- Trend charts are audit controls, not presentation cards. Use flat chart
  planes, thin separators, short range controls, and dense click targets so the
  operator can compare lanes without scrolling through repeated explanation
  panels.
- Trend project heatmaps share the active trend range. They should render as
  one cut-plane area map, not a list of cards, and must use persisted local
  history rather than sample or decorative data.
- Heatmap area represents cumulative session-window investment for a project
  within the selected range: each retained history sample contributes its
  project session count. Heatmap metadata should also expose sampled window
  count so users can distinguish intensity from evidence coverage.
- Heatmap tiles may compress labels in tiny rectangles, but the strongest
  numeric value remains the session-window count and the full project/window
  detail stays available through hover/focus metadata.
- Compressed heatmap tiles should degrade typography before allowing overlap:
  hide secondary window labels first, reduce the primary numeral next, and only
  remove the numeral entirely for dot-sized cells where hover is the only clean
  detail surface.
- Heatmap hover should use the app's own compact material tooltip, not the
  browser's native `title` bubble. Native bubbles can obscure adjacent tiles and
  make compressed labels look broken.
- Heatmap containers may use an outer radius, but internal project rectangles
  should read as Metro-style square cuts. Do not squeeze project labels into
  small or shallow tiles; hide label/detail text and rely on hover/focus
  metadata when there is not enough area for clean typography.
- Trend axes should expose compact in-between time ticks when the chart has
  enough width. These segment labels should be faint ledges for reading rhythm,
  and should yield when they collide with the selected time label.
- Trend chart callouts must render above series points and point hit targets,
  and must not intercept chart clicks. Dense point clusters should still allow
  nearest-bucket selection by clicking the chart plane.
- Trend chart pointer selection must use the SVG viewBox coordinate transform,
  not raw element width ratios, so clicked positions match plotted points even
  when the SVG letterboxes or scales responsively.
- The throughput river must keep the selected API window as its horizontal
  domain even when source history is incomplete. Blank horizontal space is the
  truthful representation of unrecorded time and makes range changes visible;
  do not stretch a short throughput history to fill every selected range.
- Trend window labels must use the API window bounds when available and include
  date-qualified endpoints for cross-day ranges. A 1D trend must not render as
  the same clock time on both sides when the chart axis spans different dates.
- Light mode must keep weak labels, icons, tree rails, and control text readable;
  do not rely on very pale gray text for operator-critical controls.
- Auto refresh defaults to `5m`. A paused refresh state may exist, but it must be
  labeled as refresh pause/off and must not be conflated with an idle session
  state.
- Keep all six footer slots fixed and labeled. In shortcut order they open
  Throughput, Activity, Live, System, Knowledge and Diagnostics. Number keys
  1–6 switch views outside text fields, composition and menus. Arrow keys,
  Home and End move between focused tabs. Hover or focus warms a panel.
  The selected fill and review badge must never shift neighboring controls.
- The trend history span (1D–30D) sits directly under the chart's time axis
  on the two trend tabs, the thing it changes. It never floats over content.
- Semantic color marks signal, not presence. A zero count keeps its slot but
  drops to neutral text, and a status dot is not repeated where a colored
  value or a label already says the same thing, so green appears only where
  something is actually moving.
- Process rails show full values. PID, CPU, memory and mapped-session readouts
  never ellipsize; the tool/project line yields space before a value does.
- A cold first scan shows real progress (record files parsed, files deferred to
  background, process sampling state, elapsed time), not static waiting copy.
  It shows no percentage: deferred files are background work, not a remaining
  denominator.
- Multilingual UI copy is part of the design surface. New operator-facing text
  must be added to every supported locale with matching placeholder tokens.
- Locale resources should stay in `ui/src/i18n.ts`; UI components should call
  the translation helper instead of embedding language-specific copy inline.
- Large interactive domains should leave `ui/src/main.tsx` as composition and
  state wiring. Reusable surfaces such as trend charts, heatmaps, inspectors,
  and their domain types belong in focused modules under `ui/src/<domain>/`.
- Review feedback is design input. If a critique exposes a reusable rule about
  hierarchy, density, contrast, controls, terminology, or auditability, fold it
  back into this document instead of leaving it only in chat history.
- Use the token family in `ui/src/styles.css` as the source of truth:
  - primary accent: refined blue
  - local movement / mapped / ok: mint green
  - running / attention / sampled process activity: brass amber
  - mismatch / error: coral red
  - neutral surfaces: violet-tinted graphite in dark mode and pearl in light
    mode. 全局配色 covers 整个 popover 的所有页面 and the workbench: every page
    uses these neutrals, so the brand stage and the data pages read as one
    product while data values keep their semantic colors
  - dark and light themes must define their own semantic tokens instead of
    relying on a single accent color with automatic inversion

## Compact view acceptance criteria

- At 430 CSS px and 100% zoom, check light and dark themes in Chinese, English
  and Japanese. Use at least 28 × 28 px targets for footer actions. Prefer
  wrapping secondary information to shrinking labels. Check long names,
  badges, empty projects and multiple projects.
- Verify that a gap between sampled intervals reads as missing. A measured
  zero and a stale sample must remain distinct. Keep axis values, units,
  dates across midnight and the historical smoothing interval visible.
  The live window stays independent of the selected historical time.
- Use the actual denominator for shares. Show a positive share below one
  percent as `<1%` or a decimal. A minimum drawing width cannot change the
  displayed number. Show the ordering basis and make every project reachable,
  including contributors outside the top four at the selected time.
- Hover is temporary. Click or Enter pins a timestamp, Escape clears it.
  Preserve the pin through refreshes while the timestamp remains in range.
  Provide the same readings through keyboard and pointer interaction.

## Implementation Contract

- Source UI lives under `ui/src`.
- Vite output lives under `ui/dist` because Go embeds it for `go test`, `go run`,
  and packaged app builds.
- `build_macos_app.sh` must build the UI before compiling the Go app.
- The app name shown to users is `Agent Load`; the module, executable, and
  configuration namespace stay `agentload`.
