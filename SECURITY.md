# Security Policy

Agent Load reads local agent activity, and with your opt-in, the content of
past agent sessions. We treat any way to reach that data from outside your
user account as a security issue.

## Supported versions

Agent Load is built from source and has no versioned releases yet. Security
fixes land on `main`; please reproduce issues against the latest `main`.

## Reporting a vulnerability

Please report vulnerabilities privately through GitHub's
[private vulnerability reporting](https://github.com/bagaking/agentload/security/advisories/new).
Do not open a public issue, pull request or discussion for a suspected
vulnerability.

Include what you can of the following:

- the affected component (server route, CLI command, native popover, UI)
- steps to reproduce, or a proof of concept
- the impact you expect, for example which data becomes readable and by whom
- the commit you tested

You should get an acknowledgement within 7 days. We will keep you updated on
the fix and credit you in the changelog unless you prefer otherwise.

## What is in scope

The security model these reports test:

- The server binds to loopback only and checks the `Host` header.
  State-changing requests reject foreign browser origins, and the page CSP
  limits scripts and connections to the local origin.
- Reading session content is off by default. It needs an explicit local
  opt-in, the current instance bearer capability, and configured transcript
  roots. The capability travels in the page fragment, never in a URL query,
  public API, metric export or lifecycle URL.
- The CLI reads the capability from an owner-only instance file and refuses
  proxies, redirects and non-loopback endpoints.
- Nothing is uploaded. Any network egress of user data is a vulnerability.

Examples of in-scope issues: another website or local user reading session
content or snapshots, bypassing the opt-in or the capability, path traversal
out of configured roots, or leaking the capability.

Out of scope: attacks that already require running code as your macOS user,
and denial of service through dev-only build tools.
