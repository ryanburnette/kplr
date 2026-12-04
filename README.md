# kplr

kplr lets you give an agent a small, deliberate slice of the environment you already use. Keep your tools, skills, files, and logins on the host, then choose what a particular sandbox needs.

## Design direction

See [Component contracts](COMPONENTS.md) for roles, the current code map, and the extension plan.

A **recipe** describes an agent’s working environment. It chooses where the agent runs, how it reaches inference, and which surfaces it can use. Docker on Colima and Codex are the current starting points. The recipe should eventually support different runtimes, agents, and model providers, including combinations with no bridge at all.

A **surface** is anything the recipe exposes to the agent, including project instructions, files, skills, shell settings, tools, network destinations, and authenticated services. Describe access at the level that matters. For a directory that means the source, target, and read or write access. For Git that can mean fetch from one repository, push to another, and manage pull requests only where needed.

A **bridge** exposes an operation backed by the host. The Git bridge is the example to build on. A sandbox can use the login you already have through a constrained interface, while the keys and tokens stay on the host. This keeps short-lived sandboxes practical without requiring a new forge token for each run. The bridge’s allowed actions and destinations are part of the recipe’s surface.

**`kplr inspect` is the review point.** Before launch, a person should be able to see what an agent can read, change, reach, and do. During a run, inspection should distinguish what the recipe declares from what is actually mounted, reachable, or active. Show credential availability without showing values.

A **component** is an implementation that participates in the recipe. The name is local to the project, the type selects a registered implementation, and the config object belongs to that type. Runtimes, bridges, and skill mounts use the same registration and validation path. Project-specific Docker and agent configuration stays with the project.

## Getting started

```sh
go install .
kplr inspect
kplr run
kplr run codex
```

Put the project manifest at `.kplr/config.json`. Run `kplr -C /path/to/project inspect` to inspect it from another directory.

```json
{
  "version": 5,
  "components": {
    "sandbox": {
      "type": "runtime/colima-compose",
      "config": {
        "firewall": {
          "firewall_table": "example_sandbox",
          "bridge_interface": "br-example"
        },
        "docker_files": [
          "Dockerfile",
          "compose.yaml",
          "compose.override.yaml"
        ],
        "tools": {
          "host": [
            "docker",
            "colima"
          ]
        },
        "mounts": [
          {
            "name": "Workspace",
            "target": "/workspace",
            "access": "rw"
          }
        ]
      }
    },
    "skills": {
      "type": "mount/host-skills",
      "config": {
        "selections": [
          {
            "name": "shell-scripting"
          }
        ]
      }
    }
  }
}
```

Version 4 manifests still load through a compatibility reader. Use version 5 for new recipes.

`kplr inspect` checks host tools, file presence, and selected skill sources without launching Docker. Mounts and container tools are declarations. Compose defines the effective container. Run recipes you trust.

`kplr run` prepares all enabled components and runs the runtime. The Colima runtime uses the Compose `sandbox` service. Pass `--build` immediately after `run` for an explicit rebuild. Set the Compose network interface to the name in `firewall.bridge_interface`. Add a `build/bridge-client` component to supply the bundled client source at `KPLR_GIT_BRIDGE_CONTEXT` for Compose additional build contexts. Add a `build/codex-version` component if the image takes the host CLI version via `KPLR_CODEX_VERSION`. Both build components use an empty config.

## Apple Container for macOS

Use `runtime/apple-container` for new sandbox recipes on Apple silicon with
macOS 26 or later and Apple Container 1.7.1. Install Apple's signed
`container` CLI, then run `container system start` and follow its kernel
setup prompt. Existing recipes select their runtime by component type.
`runtime/colima-compose` supports projects that use Docker Compose.

The Apple runtime takes an image name, a Dockerfile, an explicit build file
list, a default command, and mounts. `kplr run --build` builds the image.
`build_inputs` maps image stage names to the launch plan's artifact
variables. kplr stages these inputs as directories in the build context and
adds a named stage for each input. `build_args` maps Dockerfile argument
names to launch plan variables. `pass_env` names guest environment
variables to copy from the plan or host, and `environment` sets literal
values. Configured bridges supply their own guest connection variables.

Bind mounts use directories, with project-relative, absolute, or
`~/` sources. A mount with `volume: true` selects an Apple Container named
volume. `local_mounts` can name a project-relative JSON file with an
additional array of mounts. Give persistent mount directories ownership
that matches the guest workload.

The image needs `/bin/sh`, `nft`, and `setpriv`. At launch, kplr creates a
network for the guest and relays declared host bridges through its gateway.
A guest bootstrap installs packet filters before dropping privileges and
starting the command. The filters allow public IPv4 egress and the launch's
bridge ports, and block direct private IPv4 and non-loopback IPv6 traffic.

## Component contract


The recipe has one runtime and supports one instance of each currently shipped type. Omit a component to launch without that capability. Colima consumes the skill mounts and host listeners contributed by enabled components. Recipes with multiple components share the same runtime for a launch.

To add a built-in type, register its typed config constructor in `components.go`. Implement validation in the constructor and implement inspection and preparation on the returned component. A runtime also implements launch. A managed host bridge can use the common worker registration, specifying the worker command and the environment variables the client consumes. Colima starts registered workers, allows their local ports through the firewall, and stops the workers when Compose exits. Component implementations are currently compiled into kplr.

## Skills and tools

Run `kplr skills` to list the shared host catalog at `~/.agents/skills`. `kplr skills list <filter>` filters by name. Add selected skills to the recipe with `kplr skills add <name>...` and remove them with `kplr skills remove <name>...`.

The `mount/host-skills` component keeps its selections in `config.selections`. A selection such as `{"name":"basecamp"}` mounts read-only. Add `"access":"rw"` to allow edits. Use `kplr skills add --access rw <name>` to opt in to writes and `kplr skills add --access ro <name>` to restore read-only access. kplr resolves each selected host directory at launch and mounts it under `/home/sandbox/.agents/skills` for agent discovery. A selected skill missing from the host catalog prevents launch. `kplr inspect` shows its resolved source and access.

If the recipe uses selected skills, list its Compose files in `config.docker_files` on the Colima runtime in merge order. kplr appends the skill mounts at launch. When moving a recipe to this field, remove its old manual skill binds.

A skill gives the agent instructions and supporting files. A CLI, bridge, or credential it uses is a separate surface. Build container tools through the project's Dockerfile and list them in the runtime’s `config.tools.container` for inspection. A future tool picker should change installation or bridge configuration through the runtime that owns it.

## Inference routes

Inference describes how an agent sends model requests. A bridge is one way to reach an inference route when a credential or network connection belongs on the host. Each route declares the upstream protocol, destination, allowed model, and credential source. The adapter owns request validation, credential injection, and streaming for that protocol. An agent can also use a direct route where the recipe permits it.

The current adapters are the Codex ChatGPT Responses bridge (`bridge/codex-inference`) and the OpenAI-compatible Chat Completions bridge (`bridge/chat-inference`). Reuse the latter for another compatible service when its endpoint and credential flow match. Give genuinely different protocols or authentication flows their own adapter when a recipe needs them.

## Codex agent

Select the `agent/codex` component when a Compose image should include the kplr launcher for Codex. Use the `KPLR_AGENT_CONTEXT` additional build context and copy its `/launcher` file to `/usr/local/bin/codex` with mode 0755. Install the Codex CLI as `/usr/local/bin/codex-cli`. Pass `KPLR_CODEX_SANDBOX_MODE`, `KPLR_CODEX_DISABLE_DAEMON`, `KPLR_CODEX_EXECUTABLE`, and `KPLR_CODEX_INFERENCE` through the Compose service environment along with the inference variables below.

Set `config.executable` to choose the container executable path. It defaults to `/usr/local/bin/codex-cli`. The default `config.inference` value, `bridge`, configures the separately selected Codex inference bridge and uses ephemeral credential storage. Set `config.inference` to `native` to use the provider and credentials configured in Codex. A project can replace the whole launcher with `agent/launcher` using the same build context contract. Set `config.sandbox_mode` to `read-only`, `workspace-write`, or `danger-full-access`. It defaults to `read-only` and controls Codex tool execution inside the outer sandbox. Set `config.disable_daemon` to `true` to launch Codex with `--no-daemon`.

## OpenCode agent

Select `agent/opencode` to get the OpenCode launcher at `/launcher` in the `KPLR_AGENT_OPENCODE_CONTEXT` build context. Install the OpenCode binary at the absolute container path in `config.executable`, which defaults to `/usr/local/bin/opencode-cli`. Pass `KPLR_OPENCODE_EXECUTABLE`, `KPLR_OPENCODE_STANDALONE`, and `KPLR_OPENCODE_PREFERENCES` to the service. Set `config.standalone` to start a private server when launching OpenCode.

Mount the OpenCode data directory for session persistence and its configuration directory for editable terminal preferences. The launcher seeds `cli.json` once from `config.preferences`. With `seed_host_preferences` enabled, it also reads the host CLI theme, sidebar, thinking display, and tab mode. The rest of the host configuration stays on the host. An existing sandbox `cli.json` takes precedence. Use `agent/launcher` with `"slot":"opencode"` to provide a project launcher through the same build context.

## Brave Search bridge

Select `bridge/brave-search` with `config.secret` set to the name passed to the host secret helper. Expose `KPLR_BRAVE_URL` and `KPLR_BRAVE_TOKEN` to the sandbox search client. The bridge accepts a capability-authenticated `GET /res/v1/web/search?q=...` and forwards it to Brave Web Search using the host API key. The bridge fixes the upstream destination and result limit.

## Codex inference

To enable the Codex ChatGPT Responses bridge, add a component with `"type": "bridge/codex-inference"` and `"config": {"model": "gpt-6.2-sol"}`. Export the launcher-provided `KPLR_INFERENCE_URL`, `KPLR_INFERENCE_TOKEN`, and `KPLR_INFERENCE_MODEL` into the Compose service. Point Codex at that URL as a Responses provider with the capability as its `env_key`. Keep the Mac's Codex credential store outside the container.

The bridge uses a file-backed personal ChatGPT login on the Mac, reloads host credentials for each request, and supports one model per project. It forwards streaming Responses requests to OpenAI and closes with the container. Codex on the Mac handles sign-in and token renewal. The project manifest and `kplr inspect` show the model and credential location without exposing credential values.

## Git bridge access

Each entry in the `bridge/git` component’s `config.repositories` declares a forge, host, repository slug, SSH port, and explicit list of allowed operations. Use `forge: "github"`, `host: "github.com"`, and SSH port `22` for GitHub. kplr uses the Mac's existing SSH credentials and the applicable forge CLI. If a forge has multiple configured repositories, select one with `--repo host/owner/repo` on PR commands.

- `fetch` permits Git upload-pack, including clone, fetch, and ref listing.
- `push` permits Git receive-pack. Branch protections on the forge still apply.
- `pr_read` permits viewing and listing PR information.
- `pr_write` permits supported PR creation, edits, review, comments, close, and reopen operations.
- `pr_merge` permits the forge CLI’s PR merge operation.
- `repo_api` permits `tea api` and `gh api` REST requests under the configured `/repos/owner/repo` path. The host CLI's credentials determine which operations the forge authorizes, including repository administration. Both bridges accept `-X` for the method and `-d` with inline JSON. For example, `gh api repos/owner/repo -X PATCH -d '{"description":"New description"}'`. The GitHub bridge also accepts a leading slash.

kplr reads policy from the manifest when the sandbox starts. Mount the project’s `.kplr` directory read-only inside the container so it cannot change the next launch’s policy. The policy scopes the host bridge. Local Git operations and access that comes from another surface, such as a signed-in browser, are governed separately.

## Basecamp CLI bridge

Add a `bridge/basecamp` component with `"config": {}` to start the Basecamp API bridge. Install the Basecamp CLI at `/usr/local/libexec/basecamp` in the container and link `basecamp` to the bundled bridge client. The client provides a loopback API endpoint to the CLI. The recipe selects the CLI's default account. The bridge forwards account API requests to `3.basecampapi.com` and lets the CLI look up the login’s Basecamp identity using the Mac's stored Basecamp login and grants the operations and accounts that login can access. Login and credential management happen on the Mac. The bridge uses a new capability for each launch and closes when the container exits.

## Bridge implementations

A surface describes access granted to a sandbox. A bridge mediates that access through the host, usually to use a host login or network route. Each bridge implements a particular protocol and accepts only the capability issued for that launch.

The Go implementations live under `bridge/`. The Git bridge groups SSH, `gh`, and `tea` because they share a repository policy. The Basecamp bridge and inference bridges have separate access rules. Recipes explicitly enable a bridge and select its upstream where the implementation supports it. Agent configuration stays in each project.

The optional `bridge/chat-inference` component config declares a fixed HTTPS chat completions endpoint, the upstream model ID, and the name passed to the Mac's `~/bin/secret` helper. It is agent-independent. A container client uses `KPLR_CHAT_URL` as its API base and `KPLR_CHAT_TOKEN` as its bearer capability. The bridge forwards only requests to `/v1/chat/completions` for the declared model.

The `bridge/chrome` component discovers the Mac Chrome debugging listener when enabled. Its config can set the name and scope shown by inspection. An empty config uses the built-in labels. The runtime supplies the discovered WebSocket endpoint as `BU_CDP_WS` and allows its port through the Colima firewall.
