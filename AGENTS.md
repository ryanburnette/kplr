# `.kplr`

- Write the project name as `.kplr`, pronounced “Kepler”. The name comes from Johannes Kepler’s model of the solar system using the five Platonic solids. The leading dot refers to the project’s `.kplr` directory. Use `kplr` for the executable and preserve literal identifiers.
- Commit directly to `main`. Open a pull request only when asked.
- Read the [project glossary](COMPONENTS.md#glossary) before working on `.kplr`. Use its definitions in code, documentation, and CLI output.
- Use the README’s design direction when making architecture choices. A recipe selects the agent, runtime, inference route, and surfaces it needs.
- Treat a surface as access granted to the agent and a bridge as a host-backed operation. Describe access by resource, destination, and operation when those distinctions matter. Keep reusable host credentials on the host.
- Keep project-specific runtime configuration with each project. Docker, Colima, Codex, and the existing bridges are supported implementations. Build new interfaces around demonstrated needs as other implementations arrive.
- Treat configuration as untrusted input during inspection. Keep declared, observed, and unsupported access clear in `kplr inspect`. Show credential availability without exposing values.
- Route `.kplr` progress and errors through `writeStatus` on stderr. Use short, active messages such as “applying Colima firewall”. The embedded Colima launcher calls the internal `__status` command.
- Build information tables with `cliTable` and write them to stdout. Inspection components add surface, status, and detail cells. Keep the status readable in plain text.
- Run `go test ./...` and `go vet ./...` before committing.
