# Money Manager

A personal finance web app inspired by Realbyte Money Manager, with planned MCP access to the same ledger.

## Local development

Use Node 24, Go 1.26 or newer, and Make. From the repository root:

```sh
make run
```

Open `http://localhost:8080`. The page displays the status of the same-origin `/v1/health` endpoint.

For React hot reload, keep Go running on port 8080 and run `make dev` in another terminal. Open the Vite URL printed in that terminal. Vite proxies `/v1` requests to Go.

Run `make check` to build React and run Go's package and vet checks.

## Deploy

```sh
make deploy PROJECT=YOUR_PROJECT_ID REGION=YOUR_SERVICE_REGION
```

The default Cloud Run service name is `money-manager`. Set `SERVICE` to override it. See the [deployment guide](docs/cloud-run-deployment-guide.md) for setup, verification, and rollback.

## Current scope

The scaffold includes the Vite frontend, Go server, health endpoint, and single-container build. Clerk, Neon persistence, ledger workflows, and MCP are tracked in the [feature tracker](docs/web-feature-tracker.md). See the [API review guide](docs/api/README.md) and the [application structure guide](docs/architecture/application-structure.md) for package boundaries.
