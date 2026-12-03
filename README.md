# kplr

kplr lets you give an agent a small, deliberate slice of the environment you already use. Keep your tools, skills, files, and logins on the host, then choose what a particular sandbox needs.

## Design direction

A **recipe** describes an agent’s working environment. It chooses where the agent runs, how it reaches inference, and which surfaces it can use. Docker on Colima and Codex are the current starting points. The recipe should eventually support different runtimes, agents, and model providers, including combinations with no bridge at all.

A **surface** is anything the recipe exposes to the agent, including project instructions, files, skills, shell settings, tools, network destinations, and authenticated services. Describe access at the level that matters. For a directory that means the source, target, and read or write access. For Git that can mean fetch from one repository, push to another, and manage pull requests only where needed.

A **bridge** exposes an operation backed by the host. The Git bridge is the example to build on. A sandbox can use the login you already have through a constrained interface, while the keys and tokens stay on the host. This keeps short-lived sandboxes practical without requiring a new forge token for each run. The bridge’s allowed actions and destinations are part of the recipe’s surface.

**`kplr inspect` is the review point.** Before launch, a person should be able to see what an agent can read, change, reach, and do. During a run, inspection should distinguish what the recipe declares from what is actually mounted, reachable, or active. Show credential availability without showing values.

Build outward from working recipes. Keep project-specific Docker and tool configuration with the project, and let runtime and bridge implementations report the capabilities they actually support. Grow shared interfaces when a second implementation makes the common behavior clear.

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
  "version": 4,
  "colima": {
    "firewall_table": "example_sandbox",
    "bridge_interface": "br-example"
  },
  "git_bridge": {
    "repositories": [
      {
        "forge": "gitea",
        "host": "git.example.org",
        "repo": "owner/project",
        "ssh_port": 443,
        "allow": ["fetch", "push", "pr_read"]
      }
    ]
  },
  "docker_files": ["Dockerfile", "compose.yaml", "compose.override.yaml"],
  "shell": "zsh + Starship",
  "tools": {"host": ["docker", "colima"], "container": ["codex", "git"]},
  "mounts": [
    {"name": "Workspace", "target": "/workspace", "access": "rw"},
    {"name": "Agent instructions", "target": "/workspace/AGENTS.md", "access": "rw"}
  ],
  "bridges": [
    {"name": "Chrome", "scope": "host browser when debugging is enabled"}
  ]
}
```

`inspect` checks host tools and Docker file presence. Container tools, mounts, and bridges are declarations. It needs no Docker daemon and performs no launch. `run` configures the Colima firewall and bridges, then runs the project’s Compose sandbox service. Pass `--build` immediately after `run` to rebuild first. Set the Compose network’s bridge interface to the value declared in the manifest. kplr owns the Git bridge server and supplies client source to Compose through the `kplr_gitbridge` additional build context at `KPLR_GIT_BRIDGE_CONTEXT`. See Git bridge access for repository policies. Only run projects you trust.

Later, inspect the resolved container mounts and active bridges alongside the plan.

## Skills and tools

Run `kplr skills` to list the shared host catalog at `~/.agents/skills`. `kplr skills list <filter>` filters by name. Add selected skills to the recipe with `kplr skills add <name>...` and remove them with `kplr skills remove <name>...`.

The recipe's `skills` array declares each skill and its access. For example, `{"skills":[{"name":"basecamp"},{"name":"shell-scripting","access":"rw"}]}` mounts Basecamp read-only and allows edits to the host shell-scripting skill. Use `kplr skills add --access rw <name>` to opt in to writes and `kplr skills add --access ro <name>` to restore read-only access. kplr resolves each selected host directory at launch and mounts it under `/home/sandbox/.agents/skills` for agent discovery. A selected skill missing from the host catalog prevents launch. `kplr inspect` shows its resolved source and access.

If the recipe uses selected skills, list its Compose files in `docker_files` in merge order. kplr appends the skill mounts at launch. When moving a recipe to this field, remove its old manual skill binds.

A skill gives the agent instructions and supporting files. A CLI, bridge, or credential it uses is a separate surface. Build container tools through the project's Dockerfile and list them in `tools.container` for inspection. A future tool picker should change installation or bridge configuration through the runtime that owns it.

## Inference routes

Inference describes how an agent sends model requests. A bridge is one way to reach an inference route when a credential or network connection belongs on the host. Each route declares the upstream protocol, destination, allowed model, and credential source. The adapter owns request validation, credential injection, and streaming for that protocol. An agent can also use a direct route where the recipe permits it.

The current adapters are the Codex ChatGPT Responses bridge (`codex_inference`) and the OpenAI-compatible Chat Completions bridge (`openai_chat_inference`). Reuse the latter for another compatible service when its endpoint and credential flow match. Give genuinely different protocols or authentication flows their own adapter when a recipe needs them.

## Codex inference

To enable the Codex ChatGPT Responses bridge, add `"codex_inference": {"model": "gpt-6.2-sol"}` to the project manifest. Export the launcher-provided `KPLR_INFERENCE_URL`, `KPLR_INFERENCE_TOKEN`, and `KPLR_INFERENCE_MODEL` into the Compose service. Point Codex at that URL as a Responses provider with the capability as its `env_key`. Keep the Mac's Codex credential store outside the container.

The bridge uses a file-backed personal ChatGPT login on the Mac, reloads host credentials for each request, and supports one model per project. It forwards streaming Responses requests to OpenAI and closes with the container. Codex on the Mac handles sign-in and token renewal. The project manifest and `kplr inspect` show the model and credential location without exposing credential values.

## Git bridge access

Each entry in `git_bridge.repositories` declares a forge, host, repository slug, SSH port, and explicit list of allowed operations. Use `forge: "github"`, `host: "github.com"`, and SSH port `22` for GitHub. kplr uses the Mac's existing SSH credentials and the applicable forge CLI. If a forge has multiple configured repositories, select one with `--repo host/owner/repo` on PR commands.

- `fetch` permits Git upload-pack, including clone, fetch, and ref listing.
- `push` permits Git receive-pack. Branch protections on the forge still apply.
- `pr_read` permits viewing and listing PR information.
- `pr_write` permits supported PR creation, edits, review, comments, close, and reopen operations.
- `pr_merge` permits the forge CLI’s PR merge operation.
- `repo_api` permits `tea api` and `gh api` REST requests under the configured `/repos/owner/repo` path. The host CLI's credentials determine which operations the forge authorizes, including repository administration. Both bridges accept `-X` for the method and `-d` with inline JSON. For example, `gh api repos/owner/repo -X PATCH -d '{"description":"New description"}'`. The GitHub bridge also accepts a leading slash.

kplr reads policy from the manifest when the sandbox starts. Mount the project’s `.kplr` directory read-only inside the container so it cannot change the next launch’s policy. The policy scopes the host bridge. Local Git operations and access that comes from another surface, such as a signed-in browser, are governed separately.

## Basecamp CLI bridge

Set `"basecamp_bridge": true` in a recipe to start the Basecamp API bridge. Install the Basecamp CLI at `/usr/local/libexec/basecamp` in the container and link `basecamp` to the bundled bridge client. The client provides a loopback API endpoint to the CLI. The recipe selects the CLI's default account. The bridge forwards account API requests to `3.basecampapi.com` and lets the CLI look up the login’s Basecamp identity using the Mac's stored Basecamp login and grants the operations and accounts that login can access. Login and credential management happen on the Mac. The bridge uses a new capability for each launch and closes when the container exits.

## Bridge implementations

A surface describes access granted to a sandbox. A bridge mediates that access through the host, usually to use a host login or network route. Each bridge implements a particular protocol and accepts only the capability issued for that launch.

The Go implementations live under `bridge/`. The Git bridge groups SSH, `gh`, and `tea` because they share a repository policy. The Basecamp bridge and inference bridges have separate access rules. Recipes explicitly enable a bridge and select its upstream where the implementation supports it. Agent configuration stays in each project.

The optional `openai_chat_inference` recipe entry declares a fixed HTTPS chat completions endpoint, the upstream model ID, and the name passed to the Mac's `~/bin/secret` helper. It is agent-independent. A container client uses `KPLR_CHAT_URL` as its API base and `KPLR_CHAT_TOKEN` as its bearer capability. The bridge forwards only requests to `/v1/chat/completions` for the declared model.
