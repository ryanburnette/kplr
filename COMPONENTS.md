# Component contracts

## Glossary

| Term | Meaning in `.kplr` |
| --- | --- |
| Recipe | A project's selection of components and their settings. Each recipe selects one runtime. |
| Manifest | The file that records the recipe at `.kplr/config.json`. |
| Component | A configured instance in the recipe. In the README example, `sandbox` is its recipe-local name, `runtime/apple-container` is its type, and `config` holds the settings defined by that type. |
| Role | A job a component performs. One component can fill multiple roles. |
| Host | The trusted machine running the CLI. It supplies local resources, manages the runtime and performs bridge operations. |
| Runtime | The implementation that consumes launch inputs and manages the workload's lifecycle. Apple Container and Colima Compose also enforce the sandbox. |
| Sandbox | The enforced boundary around the workload. It governs access to files, processes, networks, and host services. |
| Workload | The process that runs inside the sandbox. It can be the configured agent or a command supplied to `kplr run`. |
| Agent adapter | A component that supplies a launcher for an agent. Built-in adapters include Codex, OpenCode and Pi. |
| Launcher | The executable entry point that starts the agent inside the sandbox. A project can supply its own with `agent/launcher`. |
| Inference route | The model, API protocol, and destination used for model requests. An inference bridge can supply the route. Codex can also use its native provider configuration. |
| Surface | Access granted to the workload. Describe the resource, destination, and operation where they matter. A read/write mount at `/workspace` and access to specific Git operations on a named repository are both surfaces. |
| Bridge | A host-backed mechanism that performs a scoped operation for the workload. A Git bridge can expose repository operations to the guest while keeping reusable credentials on the host. |
| Guest bridge client | A command inside the sandbox that calls a bridge. The recipe configures guest commands and host-side service access separately. |
| Resource provider | A component that contributes files, mounts, or build inputs. Examples include `mount/host-skills` and `build/bridge-client`. |
| Launch plan | The in-memory handoff from component preparation to the runtime. It carries launch inputs such as environment variables, skill selections, and bridge definitions. |

A surface describes what the workload can access. A bridge provides a host-backed operation through which the workload can exercise that access. A mount grants file access directly. An inference bridge fills two roles by providing a host-backed operation and selecting the inference route.

`kplr inspect` reports declared access and available host inputs. When interpreting its output, distinguish recipe declarations from observations and unsupported access. `kplr run` prepares the selected components and hands the launch plan to the runtime.

## Roles

The `.kplr` core reads the recipe, validates the composition, and coordinates preparation, launch, and cleanup. Built-in implementations form a standard library. Project implementations should be able to satisfy the same contracts at the boundaries the core exposes.

| Role | Owns | Current implementation |
| --- | --- | --- |
| Sandbox | Enforce and describe access to files, processes, networks, and host services. Every launch requires a sandbox. | Colima applies network rules in its VM. Apple Container installs network rules in the guest before dropping privileges. Each adapter defines its mounts and workload user. |
| Runtime | Start and stop the workload and consume its launch inputs. | `runtime/apple-container` and `runtime/colima-compose` each implement both roles. |
| Agent adapter | Turn an agent selection and policy into a launchable entry point. | `agent/codex`, `agent/opencode`, `agent/pi` and `agent/launcher` provide launcher artifacts. |
| Inference route | Select the model, API protocol, and destination a client uses. | The Codex Responses bridge and Chat Completions bridge currently provide both an inference route and a host bridge. Codex can also use its native provider configuration. |
| Bridge | Scope a workload's access to an operation backed by the host. | Git, GitHub, Gitea, Basecamp, Brave Search, Google Workspace, Chrome debugging, and the two inference bridges. |
| Resource provider | Contribute files, mounts, or build inputs. | Host skill mounts, the bundled bridge client, and the host Codex version input. |

A component can provide more than one role. Separate implementations when there is an independent choice worth making. Both runtimes apply their own sandbox policy through the same runtime interface.

The Chat Completions bridge uses HTTPS by default. Set `allow_http: true` only for a fixed HTTP endpoint on a trusted network. For HTTP, `.kplr` connects directly from the host without an HTTP proxy. The upstream bearer token travels over that connection.

## Current code map

- The executable entry point is `cmd/kplr`. Recipe loading, component registration, compatibility, and CLI orchestration are in `internal/cli`.
- Runtime adapters and sandbox enforcement live in `internal/runtime/apple` and `internal/runtime/colima`. Both consume the launch plan in `internal/launch`.
- Agent launcher artifacts live in `internal/agent`. Their recipe bindings live in `internal/cli`.
- Bridge services, clients, and embedded client source live in `bridge`. Their recipe bindings live in `internal/cli`.
- The skill catalog lives in `internal/skills`. The CLI owns recipe editing and resource provider registration.

Keep reusable implementation code with its role. Keep recipes, local adapters, and policy owned by a project beside its project files. Keep shared launch inputs in the launch plan and runtime-specific enforcement in the adapter packages.

## Launcher artifact contract

An agent launcher provider contributes a build context containing `/launcher`.
The default slot supplies `KPLR_AGENT_CONTEXT`. Named slots supply
`KPLR_AGENT_<SLOT>_CONTEXT`, with the slot in uppercase. Projects can
use these contexts through Apple Container build inputs or Compose.
Copy the launcher to a distinct executable path and set its mode to 0755.

Both the built-in Codex component and the project launcher component implement this contract. To substitute a project launcher, select this component and put the executable script in the project's `.kplr` directory.

```json
{
  "type": "agent/launcher",
  "config": {"launcher": "launchers/my-agent.sh"}
}
```

`inspect` reports the declared path without reading or running the launcher. At launch, `.kplr` reads a regular file beneath `.kplr` and copies it into the build context. The runtime retains ownership of the sandbox. A launcher obtains any bridge connection or inference settings through the Compose service environment.

## Guest bridge client contract

`build/bridge-client` provides a Go build context at
`KPLR_BRIDGE_CLIENT_CONTEXT`. Its `commands` map binds invocation names to
guest clients. A project can build the shared executable as `kplr-bridge`
and invoke it with a subcommand, or install aliases for selected commands.
The dispatcher itself has no service-specific branches.

A project can add a client without changing `.kplr`. Declare its directory
relative to `.kplr` in `project_clients`, and bind a command to that client:

```json
{
  "type": "build/bridge-client",
  "config": {
    "commands": {"example": "example-client"},
    "project_clients": {"example-client": "clients/example"}
  }
}
```

The selected directory supplies a standalone Go package with
`Run(command string, args []string) error` and standard-library imports.
`.kplr` stages only the selected packages. This contract adds guest command
implementations. Any host-side service access still requires a separately
configured bridge.

## Next contracts


- Define typed capabilities for other launch contributions and explicit recipe references where there is a choice of providers. Start with inference routes, so an agent can select an endpoint without knowing which bridge produced it.
- Define the sandbox contract before allowing a project-supplied runtime to launch workloads. Inspection should identify the enforcement implementation and distinguish declared access from observed access.
- Use a versioned executable protocol when a role needs project code to run on the host. Keep inspection declarative. Treat a host executable as trusted project code and specify its inputs, outputs, operating scope, and cleanup.
- Use tests to prove substitution for each capability. Use built-in components when they meet the project’s requirements.
- Preserve older recipes while changing composition. Exercise recipe parsing, inspection, skill selection, and an actual project build and launch for integration changes.
