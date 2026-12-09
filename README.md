# Money Manager

A personal finance web app inspired by Realbyte Money Manager, with planned MCP access to the same ledger.

## Local development

Use Node 24, Go 1.26 or newer, and Make. From the repository root:

```sh
make run
```

Open `http://localhost:8080`. The page displays the status of the same-origin `/api/v1/health` endpoint.

For React hot reload, keep Go running on port 8080 and run `make dev` in another terminal. Open the Vite URL printed in that terminal. Vite proxies `/api/v1` requests to Go.

Run `make check` to build React and run Go's package and vet checks.

## Clerk development setup

Set `VITE_CLERK_PUBLISHABLE_KEY` to your Clerk development instance's publishable key in `web/.env.local` and restart Vite or rebuild the frontend. For a container build, pass the publishable key using `docker build --build-arg VITE_CLERK_PUBLISHABLE_KEY` after exporting it in your shell. The key enables Clerk signup, sign-in, sign-out, and client-side route gating. Configure the Go server and database using the [Clerk onboarding instructions](docs/api/README.md#clerk-onboarding).

A signed-in browser calls `GET /api/v1/me` and submits setup to `PUT /api/v1/onboarding`. These endpoints are specified in the OpenAPI contract and tracked in [issue #17](https://github.com/MitraKumar/money-manager/issues/17). Builds without the publishable key serve the sample ledger for fixture reviews. [Browser authentication ADR](docs/adrs/adr-0003-clerk-browser-authentication.md)

## Local Postgres

Run `docker compose up -d --wait postgres`, then `docker compose run --rm -T migrate up` to apply the Goose migrations.
See the [local Postgres guide](docs/local-postgres.md) for the development connection,
migration status, and reset commands. No Neon credentials are needed.

## Deploy

```sh
make deploy PROJECT=YOUR_PROJECT_ID REGION=YOUR_SERVICE_REGION
```

The default Cloud Run service name is `money-manager`. Set `SERVICE` to override it. See the [deployment guide](docs/cloud-run-deployment-guide.md) for setup, verification, and rollback.

## Current scope

The scaffold includes the Vite frontend, Go server, health endpoint, and single-container build. Clerk, Neon persistence, ledger workflows, and MCP are tracked in the [feature tracker](docs/web-feature-tracker.md). See the [API review guide](docs/api/README.md) and the [application structure guide](docs/architecture/application-structure.md) for package boundaries.

## Sample MCP transport

See the [sample MCP guide](docs/mcp-sample.md) for the opt-in Streamable HTTP
fixture and connection check. It cannot read or write any ledger.
