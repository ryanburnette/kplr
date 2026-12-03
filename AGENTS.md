# kplr

- Commit directly to `main`. Open a pull request only when asked.
- Use the README’s design direction when making architecture choices. A recipe selects the agent, runtime, inference route, and surfaces it needs.
- Treat a surface as access granted to the agent and a bridge as a host-backed operation. Describe access by resource, destination, and operation when those distinctions matter. Keep reusable host credentials on the host.
- Keep project-specific runtime configuration with each project. Docker, Colima, Codex, and the existing bridges are supported implementations. Build new interfaces around demonstrated needs as other implementations arrive.
- Treat configuration as untrusted input during inspection. Keep declared, observed, and unsupported access clear in `kplr inspect`. Show credential availability without exposing values.
- Run `go test ./...` and `go vet ./...` before committing.
