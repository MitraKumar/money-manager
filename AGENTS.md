# AGENTS.md

## Git and GitHub workflow

Follow the [GitHub workflow](docs/github-workflow.md) for issue branches, verification, and PR handoff, and the [Git commit workflow](docs/git-commit-workflow.md) for commit messages. Commit or push only when requested directly or as part of a requested PR. Merge only when explicitly requested.

## Application structure

- Follow the [application structure guide](docs/architecture/application-structure.md) when adding or moving packages. Keep server wiring in `cmd/server`, business logic under `internal/`, and Vite React source under `web/`.
- Reuse the same business use cases for HTTP and MCP. Generate the frontend build in `internal/webassets/dist/` and keep it out of Git.
- Store architecture decision records in [`docs/adrs/`](docs/adrs/).

## Writing style

- Use a hyphen (`-`) in place of an em dash (`—`).
