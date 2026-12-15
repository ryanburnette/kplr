# Recipe composition

## Purpose

Define how `.kplr` reads a project's manifest and decides whether its components
can form a recipe. A valid recipe can still fail during preparation or launch
if the host lacks a required resource.

## Requirements

### Requirement: Manifest selection and compatibility

For `inspect`, `skills`, and `run`, `.kplr` SHALL read one JSON object from
`.kplr/config.json` under the selected project directory. It SHALL accept
manifest versions 4 and 5 and reject missing or unsupported versions.

#### Scenario: Inspect a different project

- **WHEN** the user runs `kplr -C path/to/project inspect`
- **THEN** `.kplr` reads `path/to/project/.kplr/config.json`

#### Scenario: Inspect a legacy project

- **WHEN** a valid version 4 manifest declares Colima settings and a Git repository policy
- **THEN** `.kplr` translates the settings into components in memory and applies the same composition checks as for version 5
- **AND** inspection leaves the manifest unchanged

#### Scenario: Unsupported version

- **WHEN** the manifest specifies version 6
- **THEN** `.kplr` rejects it before preparing any components

### Requirement: Component identity and settings

A version 5 manifest SHALL map recipe-local names to components under
`components`. Each name SHALL match `^[A-Za-z0-9][A-Za-z0-9._-]*$`.
Each component SHALL specify a registered `type` and a JSON object
`config` that passes that type's validation. `.kplr` SHALL reject unknown
fields in the manifest, component entries, and typed configuration objects.

#### Scenario: Local name differs from type

- **WHEN** a recipe names its valid `runtime/apple-container` component `dev.vm-1`
- **THEN** `.kplr` selects Apple Container using the component type

#### Scenario: Invalid name

- **WHEN** a component is named `dev/vm`
- **THEN** `.kplr` rejects the name

#### Scenario: Unknown type

- **WHEN** a component selects an unregistered type
- **THEN** `.kplr` reports the component name and unknown type

#### Scenario: Settings are absent or malformed

- **WHEN** a component omits `config`, supplies `null`, or supplies an array
- **THEN** `.kplr` rejects the component because its settings must be an object

#### Scenario: Unexpected setting

- **WHEN** an `agent/codex` configuration contains a misspelled field
- **THEN** `.kplr` identifies the component and the unknown field

### Requirement: Component multiplicity

`.kplr` SHALL allow at most one instance of each registered type per recipe,
even when the instances have distinct names or settings.

#### Scenario: Repeated type

- **WHEN** two components select `agent/launcher` with different launcher slots
- **THEN** `.kplr` rejects the recipe and identifies both components and the repeated type

### Requirement: Runtime selection

A recipe SHALL select exactly one component that fulfills the runtime role.
A recipe MAY omit an agent adapter and inference route.

#### Scenario: Command-only workload

- **WHEN** a recipe contains only a valid runtime configured to run a shell
- **THEN** `.kplr` accepts the recipe

#### Scenario: Missing runtime

- **WHEN** a recipe contains only an agent adapter
- **THEN** `.kplr` rejects the recipe for lacking a runtime

#### Scenario: Competing runtimes

- **WHEN** a recipe selects both Apple Container and Colima Compose
- **THEN** `.kplr` rejects the recipe because both fulfill the runtime role

### Requirement: Launcher slot ownership

Each launcher slot SHALL have at most one provider. Codex provides
`default`, OpenCode provides `opencode` and Pi provides `pi`. A project launcher SHALL
use `default` unless the recipe specifies a slot matching `^[a-z][a-z0-9]*$`.

#### Scenario: Different slots

- **WHEN** a valid runtime is paired with Codex, OpenCode and Pi
- **THEN** `.kplr` accepts all three adapters

#### Scenario: Competing launchers

- **WHEN** a project launcher omits its slot and the recipe also selects Codex
- **THEN** `.kplr` identifies both providers and rejects the conflict on `default`

### Requirement: Bridge environment variables

Configured bridges SHALL use distinct environment variable names for their
endpoints and tokens, including compatibility aliases.

#### Scenario: Chrome claims a variable used by Brave Search

- **WHEN** Chrome sets `endpoint_env` to the endpoint or token variable of a selected Brave Search bridge
- **THEN** `.kplr` rejects the recipe and reports both bridges and the conflicting variable name

### Requirement: Codex version source

A recipe SHALL select at most one source for the host Codex version.
The standalone `build/codex-version` component MAY be used without a Codex adapter.

#### Scenario: Project pins its own version

- **WHEN** a recipe selects `agent/codex` without enabling `match_host_version` or selecting `build/codex-version`
- **THEN** the adapter prepares its launcher without querying the host Codex version

#### Scenario: Duplicate version source

- **WHEN** a recipe enables `match_host_version` on `agent/codex` and selects `build/codex-version`
- **THEN** `.kplr` rejects the recipe before querying the host Codex version
