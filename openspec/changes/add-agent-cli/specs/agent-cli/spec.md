## ADDED Requirements

### Requirement: Discoverable public operations

Every public CLI operation SHALL support structured, noninteractive use.
`kplr --json help` SHALL describe the installed interface without reading
a project manifest. It SHALL expose command names, aliases, inputs, defaults,
allowed values, output schemas, error codes and side effects. Internal workers
SHALL stay outside the public interface.

#### Scenario: First use outside a project

- **WHEN** an agent requests structured help in a directory without a manifest
- **THEN** it can discover inspection, skill listing and editing, and workload execution
- **AND** it can distinguish read-only operations, recipe writes and code execution

#### Scenario: Discover an access default

- **WHEN** an agent looks up `skills add` in structured help
- **THEN** it finds the required skill names, the allowed access values `ro` and `rw`, and the default `ro`

### Requirement: Stable structured results

With global `--json`, the CLI SHALL emit newline-delimited UTF-8 JSON on
stdout without prompts, terminal formatting or prose outside records. Each
record SHALL include an integer `version`, `command` and `type`. Each completed
invocation SHALL end with exactly one `result` containing `ok` and either
`data` or `error`. Incompatible schema changes SHALL increase the version.
Without the flag, the CLI SHALL preserve its human interface.

#### Scenario: Repeat a read-only query

- **WHEN** the same query runs with identical inputs in a terminal and a pipe
- **THEN** both structured results have the same meaning and field types
- **AND** neither invocation requires confirmation or a pager

#### Scenario: Preserve workload arguments

- **WHEN** an agent runs `kplr --json run tool --json`
- **THEN** the workload receives the second `--json` unchanged

### Requirement: Inspectable access and readiness

Structured inspection SHALL distinguish declarations, observations and
unsupported checks. It SHALL identify relevant components, resources,
destinations and operations. It SHALL report missing prerequisites separately
from the success of inspection. Inspection SHALL NOT run project code,
fetch secret values or reveal credentials. Environment names MAY be shown.

#### Scenario: Missing build input

- **WHEN** a valid recipe declares a Dockerfile that is missing
- **THEN** inspection succeeds and identifies the missing file as an observed build issue
- **AND** the result makes no claim that a build succeeded

#### Scenario: Unknown credential availability

- **WHEN** confirming access would require running a project-selected secret helper
- **THEN** inspection reports availability as unknown without invoking the helper

#### Scenario: Environment access

- **WHEN** the runtime can forward a host variable through `pass_env`
- **THEN** inspection identifies the variable by name and describes the declared forwarding without printing its value

### Requirement: Predictable recipe edits

Skill edits SHALL support `--dry-run` and report the affected names and
before and after access. Applying the same request twice without intervening
changes SHALL leave the manifest unchanged on the second invocation.

#### Scenario: Preview a permission change

- **WHEN** an agent runs `kplr --json skills add --dry-run --access rw example` for a read-only selection
- **THEN** the result describes the proposed change from `ro` to `rw`
- **AND** the manifest remains byte-for-byte unchanged

#### Scenario: Repeat a successful removal

- **WHEN** an agent removes a skill that is already absent
- **THEN** the command succeeds with `changed` set to false and an empty change list

### Requirement: Actionable failures

Structured errors SHALL include a stable code, a message, and a retry
classification. They SHALL identify the offending input when known and
provide safe recovery options when available. Callers SHALL be able to
distinguish invalid input, missing prerequisites, launch failure, workload
failure and unknown completion without matching message text. Failures
SHALL return a nonzero process exit status.

#### Scenario: Invalid recipe

- **WHEN** the manifest contains two runtimes
- **THEN** the result identifies the runtime conflict and both components
- **AND** it indicates that the recipe must change before retrying

#### Scenario: Invalid arguments

- **WHEN** an agent supplies an unsupported flag after the global `--json` flag
- **THEN** it receives a structured usage error and a reference to command discovery

### Requirement: Workload isolation and outcomes

Structured runs SHALL keep workload stdout and stderr distinct from CLI
events. Each output record SHALL identify the stream and carry a bounded
base64 chunk. The CLI SHALL preserve byte order within each stream and
the exit status of a normally exited workload. It SHALL report whether
execution started or whether that fact is unknown.

#### Scenario: Untrusted output

- **WHEN** the workload writes a forged result record to stdout and binary data to stderr
- **THEN** both appear only as workload data and the CLI supplies the sole final result

#### Scenario: Nonzero workload exit

- **WHEN** the workload starts and exits with status 7
- **THEN** the final result identifies a workload failure and exit status 7
- **AND** the CLI exits with status 7

#### Scenario: Failure before execution

- **WHEN** launch preparation fails before the workload starts
- **THEN** the result identifies a preparation failure and reports that execution did not start

#### Scenario: Lost completion signal

- **WHEN** the runtime loses contact after a workload starts and cannot confirm its exit
- **THEN** the result reports unknown completion and does not recommend an automatic retry
