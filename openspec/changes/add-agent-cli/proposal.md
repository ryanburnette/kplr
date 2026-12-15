## Why

An agent using `.kplr` today has to interpret terminal tables and error messages.
For example, a successful inspection can include a missing Dockerfile. An
agent needs to distinguish a successful query from a project ready to run,
and a failed launch from a workload that ran and returned an error.

## What Changes

- Give every public CLI operation a discoverable, noninteractive interface.
- Describe command inputs, results, side effects and recovery options in
  machine-readable form, including when no valid project exists.
- Let agents inspect access and preview recipe edits before acting.
- Separate workload output from `.kplr` events and preserve workload exit status.
- Keep the existing human interface and manifest formats.

## Capabilities

### New Capabilities

- `agent-cli` — Discover and use the public `.kplr` CLI without parsing prose,
  relying on terminal state, or installing assistant-specific tooling.

### Modified Capabilities

None. Recipe composition rules stay the same.

## Impact

The CLI, inspection components, skill editor and both runtime adapters need
changes. The interface applies to the agent invoking `kplr`. Guest programs
retain their own interfaces. OpenSpec remains a development tool.
