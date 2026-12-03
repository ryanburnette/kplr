# kplr

Inspect how a project exposes files, tools, and bridges to a local sandbox.

```sh
go install .
kplr inspect
kplr run
kplr run codex
```

Put the project manifest at `.kplr/config.json`. Run `kplr -C /path/to/project inspect` to inspect it from another directory.

```json
{
  "version": 3,
  "colima": {
    "firewall_table": "example_sandbox",
    "bridge_interface": "br-example"
  },
  "git_bridge": {
    "gitea_host": "git.example.org",
    "gitea_repo": "owner/project",
    "gitea_ssh_port": 443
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

`inspect` checks host tools and Docker file presence. Container tools, mounts, and bridges are declarations. It needs no Docker daemon and performs no launch. `run` configures the Colima firewall and bridges, then runs the project’s Compose sandbox service. Pass `--build` immediately after `run` to rebuild first. Set the Compose network’s bridge interface to the value declared in the manifest. kplr owns the Git bridge server and supplies client source to Compose through the `kplr_gitbridge` additional build context at `KPLR_GIT_BRIDGE_CONTEXT`. The manifest can also set `git_bridge.github_repo`. Only run projects you trust.

Later, inspect the resolved container mounts and active bridges alongside the plan.

## Codex inference

To enable the inference bridge, add `"codex_inference": {"model": "gpt-6.2-sol"}` to the project manifest. Export the launcher-provided `KPLR_INFERENCE_URL`, `KPLR_INFERENCE_TOKEN`, and `KPLR_INFERENCE_MODEL` into the Compose service. Point Codex at that URL as a Responses provider with the capability as its `env_key`. Keep the Mac's Codex credential store outside the container.

The bridge uses a file-backed personal ChatGPT login on the Mac, reloads host credentials for each request, and supports one model per project. It forwards streaming Responses requests to OpenAI and closes with the container. Codex on the Mac handles sign-in and token renewal. The project manifest and `kplr inspect` show the model and credential location without exposing credential values.
