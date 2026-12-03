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
  "version": 1,
  "launcher": "./sandbox",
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

`inspect` checks host tools and Docker file presence. Container tools, mounts, and bridges are declarations. It needs no Docker daemon and performs no launch. `run` executes the configured project launcher with the arguments after `run`, so the launcher still owns Docker, firewall, and bridge lifecycle. Only run launchers from projects you trust.

Later, inspect the resolved container mounts and active bridges alongside the plan. Move reusable runtime operations into kplr while keeping project-specific Docker configuration with each project.
