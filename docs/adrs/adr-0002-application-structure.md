# ADR 0002 - Application structure

**Status** - Accepted

**Date** - December 8, 2026

## Context

The browser API and MCP tools operate on the same ledger and need consistent ownership, transfer, and balance rules. The chosen stack deploys Go and static React assets in one container. The repository layout needs to make those shared business rules easy to locate and test as new capabilities are added. [ADR 0001](adr-0001-software-stack.md)

## Decision

- Use one Go module and one deployable server. Use `cmd/server` to wire configuration, business services, adapters, and routes.
- Organize business packages by capability under `internal/`, starting with `ledger` and adding capabilities such as `reporting` as they are implemented.
- Keep HTTP and MCP adapters separate. Both call the same business use cases with the authenticated caller identity. Keep Postgres implementation details in `internal/postgres` and versioned schema changes in `migrations/`.
- Keep Vite React source and its dependency lockfile in `web/`. Generate the static build in `internal/webassets/dist/` before compiling Go. Embed it from `internal/webassets` and exclude the generated output from Git.

See the [application structure guide](../architecture/application-structure.md) for the directory layout and package responsibilities.

## Alternatives considered

- **Top-level packages by technical layer.** Grouping every feature under shared domain, service, and repository packages would spread individual workflows across the tree. Group by business capability and introduce smaller packages when responsibilities warrant them.
- **Separate deployables for the browser API and MCP.** Separate services could support independent scaling, but would add deployment and identity coordination. One server fits the initial release and lets both entry points use the same ledger code directly.
- **Serve React files from a runtime directory.** Copying assets separately would require the final image and server to agree on their location. Embedding makes the asset dependency explicit at compile time.

## Consequences

Business use cases can be tested independently of their transport. The Go build requires generated frontend files, so the Docker build runs Vite first. Frontend and backend changes ship together in one Cloud Run revision. Add packages as their features are implemented.
