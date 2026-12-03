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
  "version": 2,
  "colima": {
    "firewall_table": "example_sandbox",
    "bridge_interface": "br-example",
    "git_bridge_source": "git-bridge"
  },
  "docker_files": ["Dockerfile", "compose.yaml", "compose.override.yaml"],
  "shell": "zsh + Starship",
  "tools": {"host": ["docker", "colima"], "container": ["codex", "git"]},
  "mounts": [
    {"name": "Workspace", "target": "/workspace", "access": "rw"},
    {"name": "Agent instructions", "target": "/workspace/AGENTS.md", "access": "rw"}
  ],
  "bridges": [
    {"name": "Git", "scope": "configured repositories; credentials on the Mac"}
  ]
}
```

`inspect` checks host tools and Docker file presence. Container tools, mounts, and bridges are declarations. It needs no Docker daemon and performs no launch. `run` configures the Colima firewall and bridges, then runs the project’s Compose sandbox service. Pass `--build` immediately after `run` to rebuild first. Set the Compose network’s bridge interface to the value declared in the manifest. The Git bridge source stays in the project for now. Only run projects you trust.

Later, inspect the resolved container mounts and active bridges alongside the plan. Move the Git bridge source into kplr while keeping project-specific Docker configuration with each project.
