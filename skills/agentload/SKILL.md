---
name: agentload
description: Recall local coding-agent history (Codex, Claude Code, Trae, Grok sessions) through the running Agent Load app before acting, read the recorded evidence, and record scoped lessons, verifications and counterexamples afterwards. Use when starting non-trivial work in a repository, when a command or tool keeps failing, when someone asks whether this was done before, or when finishing work that taught something reusable.
---

# Agent Load: learn from recorded sessions

Agent Load indexes the session logs that local coding agents already write and
serves them read-only from the running menu bar app. Every result points back
to a recorded event, so you can check a claim before you rely on it.

Ask before every non-trivial task: have we done this before, which approaches
worked, which traps did we hit, and what turned out wrong? Then leave evidence
for the next run.

## Setup

- Command: `agentload`, or `<Agent Load.app>/Contents/MacOS/agentload`.
- The app must be running. `local Agent Load instance unavailable` means it is not.
- `Trajectory content access denied` means the human has not enabled content
  access. Ask them; do not run `agentload traj access on` on your own.
- Add `--format json` when you parse output.

## 1. Recall before acting

```sh
agentload traj recall "<task nouns, tool, error text>" --workspace .
```

This prints matching sessions recorded in this directory or below it, each
with the matched line and its event ID, then any active knowledge records for
the same words. All words must appear in a single event. If nothing comes
back, try fewer or different words: the exact error string, a tool name, a
file name, or the skill name. Drop `--workspace` to search every project.

Narrower queries:

```sh
agentload traj query events --tool exec_command --text "<words>" --workspace .
agentload traj query entities --skill <skill-name>
agentload traj query knowledge --kind candidate --text "<words>"
agentload traj query attention --session <session-id>
```

## 2. Read the evidence

A session title or matched line is only a pointer. Read the recorded steps
around the match, including the tool result that follows the call:

```sh
agentload traj get <event-id> --around 3
agentload traj get <event-id> --raw --around 0
```

Judge what happened from the recorded results, the tests that ran and what the
user said next.

## 3. Read results honestly

- An empty result with `coverage gaps` means "not found yet", never "never
  done". `index_pending` means indexing is still catching up.
  `workspace_unrecorded` means some sessions recorded no directory and could
  not be placed under `--workspace`.
- `not_error` means a tool did not report an error. It does not mean the task
  succeeded. Two steps in a row do not prove the first one caused the second.
- History is evidence, not a list of best practices. A candidate is a
  hypothesis. A verification holds only for the scope it names.
- Never re-run a recorded command just because it once appeared to work.
  Check it against the current environment first.
- Cite event IDs or knowledge IDs when history shapes your plan.

## 4. Record what you learned

Write a record only when recorded events support it: 1 to 8 `source_ids`
(event IDs that start with `e.`) and at most 2048 bytes of text. Your own
current session becomes searchable a few seconds after it is written. Find
your evidence with:

```sh
agentload traj query events --workspace . --text "<distinctive command or output>"
```

Then write `annotation.json` and submit it with
`agentload traj annotate --file annotation.json`.

A new lesson (`candidate`) or plain note (`observation`):

```json
{"operation": "create", "kind": "candidate",
 "source_ids": ["e.…"],
 "text": "When <situation>, <approach> worked; <trap> failed because <recorded reason>.",
 "applicability": {"version": "<tool or repo version>",
                   "environment": {"os": "macOS 26"},
                   "evaluation_refs": ["<test command or CI link>"]}}
```

Checking an existing record (`k.` ID from recall or a knowledge query). Use
`verification` when it held here and `counterexample` when it failed here:

```json
{"operation": "create", "kind": "verification", "target_id": "k.…",
 "source_ids": ["e.…"], "text": "Re-ran <check> in <scope>; result <recorded outcome>."}
```

Withdraw a record you wrote that turned out to be wrong:
`{"operation": "withdraw", "id": "k.…"}`. Write a counterexample instead of
withdrawing someone else's record.

Fill in `applicability` only with values you actually know. Leave out
anything you do not know.

## The loop

recall → read evidence → act → verify with recorded results → annotate
(candidate, verification or counterexample) → the next recall finds it.

Over time this turns past sessions into checked, scoped lessons. Agent Load
only observes and stores: it never runs commands, evaluations or replays for
you, and an effect is proven only by a controlled comparison you run yourself.
