# kplr

- Commit directly to `main`. Open a pull request only when asked.
- Keep project Dockerfiles and Compose settings in each project. kplr reads the project manifest and delegates runtime operations to its configured launcher.
- Treat configuration as untrusted input during inspection. Report declared access and observed state accurately. Show credential availability without exposing values.
- Run `go test ./...` and `go vet ./...` before committing.
