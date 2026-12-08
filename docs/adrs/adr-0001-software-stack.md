# ADR 0001 — Go, React, Neon, and Cloud Run

**Status** · Accepted  
**Date** · December 8, 2026

## Context

Money Manager needs an authenticated web app for personal-finance workflows and a remote MCP endpoint that gives authorized agents access to the same ledger. The first deployment should fit within free-tier allowances at personal or small-pilot traffic. The parent Money Tracker pilot uses Cloudflare Workers and D1. This ADR governs the Money Manager app in this directory.

## Decision

| Area | Choice |
| --- | --- |
| Frontend | React built as static files. Reuse the existing Next.js static export if carrying over the parent UI. Use Vite for a fresh React frontend. |
| Backend | Go serves the frontend files, web API, and MCP endpoint from one origin. |
| Database | Neon Postgres stores user-owned ledger data. Go owns database access and migrations. |
| Hosting | Deploy one container to Google Cloud Run using request-based billing and zero minimum instances. Build React and Go in separate stages of the container build. |
| Agent access | Serve remote MCP at `/mcp` over Streamable HTTP. Web and MCP entry points share ledger services, validation, and ownership checks. Release read tools first, then add agent-proposed changes with explicit user approval. |

Serve web API and authentication routes ahead of any React navigation fallback. Cache fingerprinted assets and revalidate the HTML entry point. Keep database credentials and session secrets in runtime configuration. [Cloud Run container contract](https://docs.cloud.google.com/run/docs/container-contract) · [Go MCP SDK](https://go.sdk.modelcontextprotocol.io/protocol/)

## Rationale and tradeoffs

One deployment and one origin simplify browser sessions, OAuth callbacks, and coordinated frontend and backend releases. Go runs as a standard HTTP service and Neon provides managed Postgres. A single origin also lets the React frontend call the web API with relative URLs.

Cloud Run and Neon can both scale down when idle, so the first browser or MCP request may encounter two cold starts. Static requests served by Go count toward Cloud Run usage. The free tier is a pilot cost target on a billing account. Verify regional pricing and monitor actual compute, requests, network transfer, and image storage. Test the first browser navigation and first MCP call after an idle period before relying on the deployment. [Cloud Run pricing](https://cloud.google.com/run/pricing) · [Neon Free plan](https://neon.com/blog/neon-free-plan-1-gb-per-project)

## Alternatives considered

- **Cloudflare Workers, static assets, and D1.** Reuses the parent stack and offers free static delivery and built-in scheduling. A standard Go container on Cloudflare requires Workers Paid. [Cloudflare pricing](https://developers.cloudflare.com/workers/platform/pricing/)
- **Cloudflare static frontend with Go on Cloud Run.** Static assets can load while Go starts. Revisit if frontend cold starts or static traffic become material. Preserve the browser’s same-origin API through a proxy if adopting this split. [Cloudflare static asset billing](https://developers.cloudflare.com/workers/static-assets/billing-and-limitations/)
- **Go and Neon on Render Free.** A viable single-service pilot option with a documented idle spin-down after 15 minutes. [Render Free](https://render.com/docs/free)
- **HTMX with Go templates.** Suitable for server-rendered forms and tables. React supports the planned interactive reports and chat and gives us a path to reuse the existing React UI.

## Follow-up

Choose the frontend build path based on how much existing UI is reused. Use Clerk for browser authentication as specified in [ADR 0003](adr-0003-clerk-browser-authentication.md). Select the MCP authorization implementation, then validate the deployed stack with login, a transaction write, a report, and an MCP read after idle. Scheduling and receipt storage are tracked as feature-level decisions. [Web app and MCP feature tracker](../web-feature-tracker.md)
