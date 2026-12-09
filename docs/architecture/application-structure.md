# Money Manager application structure

Money Manager uses one Go module and one deployable server. Organize business logic by capability and keep HTTP, MCP, and database code at the boundaries. Build the Vite React frontend into static assets and embed them in the Go binary for the Cloud Run deployment. [Application structure ADR](../adrs/adr-0002-application-structure.md) · [Software stack ADR](../adrs/adr-0001-software-stack.md) · [Deployment guide](../cloud-run-deployment-guide.md)

## Directory layout

```text
moneymanger/
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── ledger/
│   ├── reporting/
│   ├── httpapi/
│   ├── mcp/
│   ├── postgres/
│   └── webassets/
│       ├── embed.go
│       └── dist/          # Generated, ignored by Git
├── migrations/
├── web/
│   ├── src/
│   ├── package.json
│   └── package-lock.json
├── Dockerfile
├── go.mod
└── docs/
```

| Directory | Responsibility |
| --- | --- |
| `cmd/server` | Read configuration, wire services and adapters, register routes, and start the server. |
| `internal/ledger` | Own accounts, transactions, transfers, balance rules, and ledger use cases. |
| `internal/reporting` | Define filtered summaries and reporting queries over confirmed entries. |
| `internal/httpapi` | Decode and validate browser requests, invoke use cases with the authenticated user, and return HTTP responses. |
| `internal/mcp` | Define agent tool contracts and pass authorized requests to the same use cases as the web API. |
| `internal/postgres` | Connect to Neon and implement persistence, reporting queries, and transaction boundaries. |
| `migrations` | Store versioned Postgres schema changes. |
| `web` | Store the Vite configuration, React source, and frontend dependency lockfile. |
| `internal/webassets` | Embed and serve the generated frontend. |

Add packages as their features are implemented. Start with files inside each business package, such as `account.go` and `transfer.go` in `ledger`. Split packages when the responsibilities warrant it.

## Dependency direction

HTTP and MCP adapters call business use cases. Business packages define the persistence operations they need, and the Postgres adapter implements them. Keep browser response types, MCP tool schemas, and database row types in their respective adapters.

For example, both a browser transfer request and an approved MCP transfer use the same ledger operation. The operation applies the same ownership and balance rules, while Postgres persists both sides of the transfer atomically. Both entry points use the authenticated identity supplied by their transport.

## Frontend build and serving

During development, run Vite with hot reload and proxy `/api/v1` to the Go server. For deployment, the Docker build compiles React first, places the output in `internal/webassets/dist/`, then compiles `cmd/server`. The embed directive lives in `internal/webassets/embed.go` because Go resolves embed paths relative to that package. Commit the frontend source and lockfile and generate the static output during the build.

Serve browser pages, `/api/v1/*`, and `/mcp` from the same Go service. Register API and MCP routes before the React navigation fallback. Cache fingerprinted assets and revalidate the HTML entry point so browsers pick up new releases.

## Related documents

- [Web and MCP feature tracker](../web-feature-tracker.md)
- [Database structure](db-structure.dbml)
- [Architecture decision records](../adrs/)
