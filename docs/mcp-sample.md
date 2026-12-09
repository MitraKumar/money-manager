# Sample Money Manager MCP transport

This is the synthetic transport proof from [#31](https://github.com/MitraKumar/money-manager/issues/31). It exposes one read-only tool, `get_sample_spending_summary`. Only the month `2026-12` exists in the samples. The structured result reports INR in integer minor units and includes `sampleData: true`. The handler has no access to accounts, credentials, Postgres, or ledger writes.

## Run locally

Start the Go-served build with the fixture explicitly enabled:

```sh
MONEY_MANAGER_MCP_SAMPLE=true make run
```

In another terminal, verify the end-to-end initialize, tool list, and sample tool call using curl and jq:

```sh
bash scripts/smoke-mcp-sample.sh http://localhost:8080/mcp
```

The app does not register `/mcp` if the flag is unset. `make check` runs the official Go MCP client against the local handler. The Go SDK also negotiates the previous `2025-11-25` protocol for older clients. The endpoint is stateless and returns JSON for request/response operations; it does not use a standalone SSE stream, resumable sessions, or cross-origin browser access.

## Verify a PR preview

The existing preview workflow enables the sample fixture explicitly on its tagged, synthetic Cloud Run revision. It exercises the same smoke script before publishing the preview link. Keep the flag unset in any production configuration. Do not reuse this fixture as a production MCP server.

To test a published PR preview with a compatible Streamable HTTP client, use the preview URL with `/mcp` appended. This sample endpoint does not use OAuth and must never receive account credentials or real financial information. The official Go SDK is the reference client for this proof; a successful connection there does not establish that ChatGPT supports the same setup.

[OpenAI's custom-server setup](https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt) documents the direct connection for supported workspaces. [Site-hosted personal plugins](https://help.openai.com/en/articles/20001547-hosting-a-plugin-with-chatgpt-sites) are a separate candidate for personal ChatGPT. Confirm the chosen user-facing client before relying on it. The production OAuth scopes, account mapping, and revocation belong in [#33](https://github.com/MitraKumar/money-manager/issues/33).
