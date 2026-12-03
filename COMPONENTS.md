# Component contracts

A recipe names component instances and selects their implementations. A component type owns its configuration schema. The kplr core reads the recipe, validates the composition, and coordinates preparation, launch, and cleanup. Built-in implementations form a standard library. Project implementations should be able to satisfy the same contracts at the boundaries the core exposes.

## Roles

| Role | Owns | Current implementation |
| --- | --- | --- |
| Sandbox | Enforce and describe access to files, processes, networks, and host services. Every launch requires a sandbox. | The Colima launcher applies network rules. Compose defines mounts, container privileges, and the workload user. |
| Runtime | Start and stop the workload and consume its launch inputs. | `runtime/colima-compose` provides both runtime and sandbox capabilities today. |
| Agent adapter | Turn an agent selection and policy into a launchable entry point. | `agent/codex` and `agent/launcher` provide launcher artifacts. A project can configure OpenCode in its image. |
| Inference route | Select the model, API protocol, and destination a client uses. | The Codex Responses bridge and Chat Completions bridge currently provide both an inference route and a host bridge. Codex can also use its native provider configuration. |
| Bridge | Scope a workload's access to an operation backed by the host. | Git, Basecamp, Chrome debugging, and the two inference bridges. |
| Resource provider | Contribute files, mounts, or build inputs. | Host skill mounts, the bundled bridge client, and the host Codex version input. |

A component can provide more than one role. Separate implementations when there is an independent choice worth making. For example, Docker and Colima can stay paired in the standard runtime while that runtime is the only implementation that applies kplr's outer sandbox policy.

## Current code map

- The recipe registry, version compatibility, and CLI lifecycle are in `components.go`, `legacy.go`, and `main.go`.
- Runtime and sandbox orchestration live in `colima.go` and `colima.sh`.
- Agent launcher artifacts live in `agent/`. Their recipe bindings are in `agent_components.go`.
- Bridge services and clients live in `bridge/`. Their recipe bindings are in `bridge_components.go`.
- Resource provider implementations and skill selection live in `build_components.go` and `skills.go`.

Keep reusable implementation code with its role. Keep recipes, local adapters, and policy owned by a project beside its project files. Move runtime and resource code into role packages as stable interfaces emerge.

## Launcher artifact contract

An agent launcher provider contributes a build context containing `/launcher`. The Colima runtime exposes it to Compose at `KPLR_AGENT_CONTEXT`. A Compose project can copy that file to its chosen executable path and set its mode to 0755. The entry point receives the user's command arguments and runs inside the container.

Both the built-in Codex component and the project launcher component implement this contract. To substitute a project launcher, select this component and put the executable script in the project's `.kplr` directory.

```json
{
  "type": "agent/launcher",
  "config": {"launcher": "launchers/my-agent.sh"}
}
```

`inspect` reports the declared path without reading or running the launcher. At launch, kplr reads a regular file beneath `.kplr` and copies it into the build context. The runtime retains ownership of the sandbox. A launcher obtains any bridge connection or inference settings through the Compose service environment.

## Next contracts

- Define typed capabilities for other launch contributions and explicit recipe references where there is a choice of providers. Start with inference routes, so an agent can select an endpoint without knowing which bridge produced it.
- Define the sandbox contract before allowing a project-supplied runtime to launch workloads. Inspection should identify the enforcement implementation and distinguish declared access from observed access.
- Use a versioned executable protocol when a role needs project code to run on the host. Keep inspection declarative. Treat a host executable as trusted project code and specify its inputs, outputs, operating scope, and cleanup.
- Generalize OpenCode using the same launcher contract where it fits. Use tests to prove substitution. Use built-ins when they meet the project’s requirements.
- Preserve older recipes while changing composition. Exercise recipe parsing, inspection, skill selection, and an actual project build and launch for integration changes.
