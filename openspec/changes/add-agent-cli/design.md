## Context

The CLI dispatches commands in `internal/cli`. Inspection components currently
write display cells directly. Apple Container starts child processes and
Colima replaces the CLI process with a shell launcher. Both paths need an
explicit way to distinguish launch failures from workload exits.

## Goals / Non-Goals

An agent should be able to discover, inspect, decide, act and verify using
the installed binary alone. Keep normal terminal use and existing recipes
working. This change adds no model dependency, agent detection, background
service or new authority to execute project code.

## Decisions

### Use an explicit global flag

Start with `kplr --json help` anywhere. Use `kplr --json -C DIR inspect`
for a project. Keep flags before the command so workload arguments like
`kplr --json run tool --json` pass through. Do not guess the caller from a
TTY or environment variable. Advertise this entry point in plain help.

Use one JSON object per line on stdout. Short operations return one final
record. Runs can stream events before the final record. For example, a
second request to add an already selected skill can return:

```json
{"version":1,"command":"skills add","type":"result","ok":true,"data":{"changed":false,"changes":[]}}
```

Use typed facts for both the terminal and JSON renderers. Keep component
names, provenance, operations and availability in separate fields. Never
derive JSON by splitting display text. Return stable error codes and safe
next actions as data. Treat all project strings and workload bytes as
untrusted content. An agent decides whether a suggested action is authorized.

### Keep launch and workload outcomes separate

Use a supervising process in structured mode. Each runtime needs a distinct
control channel for start, failure and exit. Keep that channel outside the
workload. Capture output incrementally, preserve stream identity, and encode
arbitrary bytes as base64. A workload printing JSON cannot emit a control
event. Keep stdin available for explicitly supplied workload input. Interactive
sessions can continue to use the normal terminal interface.

### Preview edits without launching anything

Use the same skill selection calculation for preview and apply. Recompute
against the current manifest on apply. Preview grants no permission and
does not reserve state. A launch may run arbitrary project code, so discovery
must describe its side effects without promising to simulate them.

## Risks / Trade-offs

- Encoding output adds size. Bound each chunk and keep ordinary runs raw.
- A runtime can fail after launch. Report an unknown outcome if completion
  cannot be confirmed. Do not suggest automatic retries of side effects.
- Workload output may itself contain sensitive data. Forward it only as
  workload output and keep it out of diagnostics and discovery records.

## Migration Plan

Ship discovery and the common record format first. Add inspection, skill
operations and runtime support with contract tests. Advertise support only
for implemented operations. Existing invocations keep their current defaults.
