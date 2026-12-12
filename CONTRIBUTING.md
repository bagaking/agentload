# Contributing to Agent Load

Thanks for helping. This guide covers the local setup, the checks a change
must pass, and the rules that keep Agent Load's readings trustworthy.

## Ground rules

- **Data truth comes first.** A UI change must not change what a metric means,
  hide a sampling gap, or mix semantic families. Recent movement, known
  sessions, process pressure, CPU, memory and role splits go through the
  metric semantic layer and must agree across header metrics, project rows,
  trend charts, hover panels and detail inspectors. The contracts are
  [metric semantics](docs/agent-load-metric-semantics.md) and the
  [UI design system](docs/agent-load-ui-design-system.md).
- **Missing is not zero.** When evidence is absent or partial, say so in the
  UI. Never fill a gap with an estimate or a sample value.
- **No long-lived compatibility layers or fallbacks.** Migrate structural
  changes automatically, idempotently and in recoverable batches, then delete
  the old structure. Data whose meaning changed stays a separate legacy
  series; it is never converted approximately or mixed with current numbers.
- **Prefer the simplest thing that meets the need**, and prefer mature,
  maintained libraries (check the existing dependencies first) over writing
  your own.
- **Keep it local.** Agent Load never uploads user data. Tests and fixtures
  use synthetic sessions only; never commit real transcripts, session logs or
  screenshots of them.

## Setup

You need macOS with the Xcode Command Line Tools, Go 1.26.10+, and Node.js
22.12+.

```sh
git clone https://github.com/bagaking/agentload.git
cd agentload
npm ci --prefix ui
```

## Development loop

The Go binary embeds the UI build from `ui/dist` at compile time, so rebuild
the UI before running:

```sh
npm --prefix ui run build && go run .
```

The app serves the popover at `/` and the trace and knowledge workbench at
`/dashboard` on `127.0.0.1:8642` (or a random free port).

- Go code lives at the repository root and in `internal/`.
- The UI lives in `ui/src` (React, TypeScript, Vite, Tailwind). Components use
  semantic class names and the design tokens in `ui/src/styles/base.css`.
  The stylesheet entry point is `ui/src/styles.css`.
  `ui/src/tailwind.css` is the Tailwind entry with the base reset.
- The native popover shell is `native_popover_darwin.m`.

## Before you open a pull request

Run the full gate from the repository root.

```sh
scripts/quality_gate.sh
```

The gate checks locales, runs UI and offline verifier tests, then builds the UI
with TypeScript checks. Go vet and tests use the freshly embedded assets.
CI runs `scripts/quality_gate.sh --bundle` to include the macOS app in that build.

For changes under `ui/src`, follow these steps.

- Commit the rebuilt `ui/dist` together with the source. CI fails when
  `ui/dist` does not match a fresh build.
- Add every new string to all three locales (English, Chinese, Japanese) in
  `ui/src/i18n.ts`, with the same placeholders. `node scripts/validate_locales.js`
  rejects missing, unused or mismatched keys.
- Check both themes and all three languages at the popover width (430 px).

If your change alters accepted behavior, update the matching document under
`docs/` in the same pull request. Formal docs record requirements and
accepted designs, not investigation notes.

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/):
`type(scope): summary`, for example `fix(popover): keep the footer visible
while scanning`. Common types are `feat`, `fix`, `perf`, `refactor`, `test`,
`docs` and `style`; common scopes are `popover`, `workbench`, `knowledge`,
`trajectory` and `storage`.

## Reporting bugs and proposing features

Use the issue templates. For bugs, include the macOS version, how you built
the app, what you expected and what you saw. Diagnostics → export produces a
sanitized evidence bundle you can attach; read it before sharing.

Report security issues privately; see [SECURITY.md](SECURITY.md).

By contributing, you agree that your contributions are licensed under the
[MIT License](LICENSE).
