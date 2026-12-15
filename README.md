# `.kplr`

`.kplr` runs an agent in a project-configured sandbox. A recipe selects
the runtime, agent launcher, inference route, and resources the agent can
use. Host bridges give the sandbox access to specific services using the
host's existing credentials.

The name `.kplr` (pronounced “Kepler”) comes from [Johannes Kepler’s
model of the solar system](https://mathshistory.st-andrews.ac.uk/Biographies/Kepler/),
which used the five Platonic solids to explain the spacing of the planets.
The leading dot is a nod to each project’s `.kplr` directory.

See the [glossary](COMPONENTS.md#glossary) for the terms used in recipes,
`kplr inspect`, and the component contracts.

## Host and sandbox

The **host** is the trusted machine where you run `kplr`. Its operator
provides the container tools, storage, network connections and credentials.
For example, if a workspace lives on an SMB share over Tailscale, connect
and mount it on the host first. The recipe can then grant access to that
directory if the runtime supports it.

The **project** supplies the recipe, image definition and toolchain.
The **runtime** starts the workload and enforces the sandbox. A bridge
lets the workload request a host operation while reusable credentials
stay on the host. The CLI coordinates one launch at a time per invocation.
It requires no separate `.kplr` daemon.

Review a project's recipe, build files, mounts, environment forwarding
and Compose configuration before running it. `kplr inspect` reports
declarations and selected host checks. It cannot verify every effect of
an image build or a Compose service. The built-in network policies allow
public IPv4 traffic by default.

The [recipe spec](openspec/specs/recipes/spec.md) covers accepted manifests.
The [runtime spec](openspec/specs/runtime/spec.md) covers preparation,
launch and cleanup. Propose changes to those rules under
`openspec/changes/`. Run `openspec validate --all --strict` to check the
specs and `go test ./...` to check the implementation.

## Use `.kplr`

Build and install the CLI with `go install ./cmd/kplr`. From a project
containing `.kplr/config.json`, run:

```sh
kplr inspect
kplr run --build
kplr run
kplr run <command> [args...]
```

`inspect` shows the recipe's declared access and available host inputs.
`run --build` builds or refreshes the image before launching. Run
`kplr -C /path/to/project inspect` to inspect from another directory.

For Apple silicon with macOS 26 or later, install Apple Container and run
`container system start`. For Docker Compose projects, select
`runtime/colima-compose` and start Colima.

## Configure a project

Use a version 5 manifest at `.kplr/config.json`. The component names are
local to the recipe. Each component's `type` selects its implementation
and determines its `config` fields. A recipe selects one runtime. Version 4
manifests load through a compatibility reader.

```json
{
  "version": 5,
  "components": {
    "sandbox": {
      "type": "runtime/apple-container",
      "config": {
        "image": "kplr-example:local",
        "dockerfile": "Dockerfile",
        "build_files": [".kplr/gitconfig.sandbox", ".kplr/zshrc.sandbox"],
        "command": ["/bin/sh"],
        "mounts": [
          {"source": ".", "target": "/workspace", "access": "rw"}
        ]
      }
    },
    "skills": {
      "type": "mount/host-skills",
      "config": {
        "selections": [{"name": "shell-scripting"}]
      }
    }
  }
}
```

Keep the Dockerfile, launch configuration, agent configuration, and
service settings with the project. Use read-only mounts for recipe files.
Grant only the mount access and host operations the workload needs.

### Git and Zsh configuration

For new projects, put sandbox Git and Zsh configuration in
`.kplr/gitconfig.sandbox` and `.kplr/zshrc.sandbox`. The Apple Container
runtime stages each path listed in `build_files` at the same relative path
in the build context. Existing projects can keep their declared paths as
long as the Dockerfile uses the same paths.

For the manifest above, add the two files and use this Dockerfile.

```dockerfile
FROM debian:trixie-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends git nftables util-linux zsh \
    && rm -rf /var/lib/apt/lists/*
COPY .kplr/gitconfig.sandbox /etc/gitconfig.sandbox
COPY .kplr/zshrc.sandbox /home/sandbox/.zshrc
ENV GIT_CONFIG_GLOBAL=/etc/gitconfig.sandbox
ENV ZDOTDIR=/home/sandbox
```

If you also build from the project root with a Docker context allowlist,
include the directory and both files in `.dockerignore`.

```dockerignore
*
!Dockerfile
!.kplr/
!.kplr/gitconfig.sandbox
!.kplr/zshrc.sandbox
```

### Runtime configuration

- **Apple Container** uses a Dockerfile with `/bin/sh`, `nft`, and
  `setpriv` in the guest image. Declare extra build context paths in
  `build_files`, map build arguments and named artifacts with `build_args`
  and `build_inputs`, and set guest variables with `environment` and
  `pass_env`. Mount directories with `ro` or `rw` access, and set
  `volume: true` to use a named volume. Add machine-specific mounts through
  a JSON array referenced by `local_mounts`.
- **Colima Compose** takes an ordered list of project files in
  `docker_files` and a `firewall` with `firewall_table` and
  `bridge_interface`. The Compose `sandbox` service describes the
  workload, and its network interface must match the rule configuration.

### Agent and service configuration

- Use `agent/codex`, `agent/opencode`, `agent/pi` or `agent/launcher` to contribute
  a launcher to the image. Install the agent binary and keep its provider,
  plugin, and state configuration in the project.
- To build with the host Codex version, set `"match_host_version": true`
  in `agent/codex`. During launch preparation `.kplr` runs `codex --version`
  on the host. Map `KPLR_CODEX_VERSION` to the Dockerfile argument used
  to install Codex. For example, Apple Container accepts
  `"build_args": {"CODEX_VERSION": "KPLR_CODEX_VERSION"}`.
  Leave the setting off for a pinned version. Existing recipes and custom
  launchers can still use `build/codex-version` separately. Choose one source.
- Keep OpenCode preferences in a project-owned `cli.json` and copy or mount
  it at `$XDG_CONFIG_HOME/opencode/cli.json` (default `~/.config/opencode/cli.json`)
  in the sandbox. The launcher leaves settings alone by default. Existing
  recipes using `preferences` or `seed_host_preferences` still seed a missing file.
- Inference bridges declare a model and, where supported, the upstream
  endpoint and host credential source. For a host credential helper, set
  `secret_helper` to the executable and `secret` to its lookup name.
- Enable a service bridge only when the recipe needs it. For example,
  [repository bridges](#repository-bridges) scope access by repository and operation, and
  `bridge/brave-search` supplies `KPLR_BRAVE_SEARCH_URL` and
  `KPLR_BRAVE_SEARCH_TOKEN` to a compatible search client.
- Each bridge needs distinct endpoint and token environment variables.
  For Chrome, `endpoint_env` defaults to `BU_CDP_WS`. The optional
  `name` and `scope` describe the project’s intended use. They do not
  restrict browser debugging. `kplr inspect` shows declared bridge access
  without starting services or fetching credentials.
- For `bridge/gws`, set `allow` to space-separated Workspace API method
  paths such as `calendar events list`, or use `["*"]` for all Workspace
  API methods available to the managed Google account. The guest client
  forwards JSON query parameters and request bodies using `--params` and
  `--json`. Use `--output FILE` to save a download in the guest. Authentication
  and manager-container paths stay on the host.
- Use `kplr skills` to inspect the host catalog. Use
  `kplr skills add <name>` and `kplr skills remove <name>` to edit the
  recipe. Skills mount read-only by default.

### Repository bridges

Select Git transport, GitHub and Gitea independently. Each bridge gets
its own endpoint, launch token and repository policy. This example adds
GitHub PR reads to a recipe without granting Git transport. Add these
entries under `components` and build the guest client into the image.

```json
{
  "reviews": {
    "type": "bridge/gh",
    "config": {
      "repositories": [
        {"host": "github.com", "repo": "owner/project", "allow": ["pr_read"]}
      ]
    }
  },
  "clients": {
    "type": "build/bridge-client",
    "config": {"commands": {"gh": "gh"}}
  }
}
```

| Component | Guest command binding | Repository settings |
| --- | --- | --- |
| `bridge/git` | `"git-bridge": "git"` | Set `forge` to `github` or `gitea`, plus `host`, `repo`, `ssh_port` and `allow`. Use `fetch` or `push`. |
| `bridge/gh` | `"gh": "gh"` | Use `github.com`, a repository slug and an allowlist. |
| `bridge/tea` | `"tea": "tea"` | Use the Gitea hostname, a repository slug and an allowlist. |

Forge operations are `pr_read`, `pr_write`, `pr_merge`, `issue_read`,
`issue_write` and `repo_api`. The last grants broader repository API
access, including writes. Both clients support scoped issue listing and
creation through the repository issues API. Tea also supports issue
commands. PR checkout runs Git locally and needs separate fetch access.

Existing recipes that grant forge operations through `bridge/git` still
work. To migrate one forge, move all its forge operations into the new
component, remove any empty Git entries and update the guest command
binding in the same change. Keep other commands in the map. Check
`kplr inspect` and rebuild with `kplr run --build`. A recipe cannot
grant access to the same forge through both policies.

### Run the Pi coding harness

Add `"assistant": {"type": "agent/pi", "config": {}}` to `components`.
The launcher uses `/usr/local/bin/pi` by default. Set `config.executable`
to the absolute path of the Pi binary if the image installs it elsewhere.

For Apple Container, include these settings in the runtime config:

```json
{
  "build_inputs": {"pi-launcher": "KPLR_AGENT_PI_CONTEXT"},
  "pass_env": ["KPLR_PI_EXECUTABLE"],
  "command": ["/usr/local/bin/kplr-pi"]
}
```

In a sandbox image with Node.js and npm, install [Pi](https://pi.dev/)
and copy the launcher to its own path:

```dockerfile
RUN npm install -g --ignore-scripts @earendil-works/pi-coding-agent@1.10.0
COPY --from=pi-launcher /launcher /usr/local/bin/kplr-pi
RUN chmod 0755 /usr/local/bin/kplr-pi
```

Run `kplr run --build kplr-pi --version` to check the installation.
Keep Pi provider and session configuration in the project. The adapter
forwards arguments and standard streams without importing host Pi settings
or credentials. For Colima Compose, map the same build context and
executable variable in the sandbox service.

## Extend `.kplr`

A component provides a runtime, launcher, inference route, bridge, or
resource. Implement the role's contract and register a typed configuration
constructor in [the component registry](internal/cli/components.go).
Inspection describes access. Preparation contributes launch inputs. The
runtime owns enforcement, process execution, and cleanup.

Use `build/bridge-client` to bind guest command names to built-in or
project-supplied clients.
Use `agent/launcher` for a project-supplied launcher. Built-in component
implementations are compiled into `.kplr`. See [Component contracts](COMPONENTS.md)
for extension boundaries and the source layout.
