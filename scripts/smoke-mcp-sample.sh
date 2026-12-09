#!/usr/bin/env bash
# Exercise only the public synthetic Money Manager MCP fixture.
set -euo pipefail

endpoint="${1:?usage: bash scripts/smoke-mcp-sample.sh MCP_ENDPOINT_URL}"
protocol=2025-11-25

post() {
  curl --fail --silent --show-error --max-time 30 \
    -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    "$@" "$endpoint"
}

reply="$(post --data '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"money-manager-smoke","version":"1"}}}')"
jq -e --arg version "$protocol" '.result.protocolVersion == $version' <<< "$reply" >/dev/null

post -H "MCP-Protocol-Version: $protocol" \
  --data '{"jsonrpc":"2.0","method":"notifications/initialized"}' >/dev/null

post -H "MCP-Protocol-Version: $protocol" \
  --data '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}' |
  jq -e '.result.tools | length == 1 and (.[0] | .name == "get_sample_spending_summary" and .annotations.readOnlyHint == true)' >/dev/null

post -H "MCP-Protocol-Version: $protocol" \
  --data '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_sample_spending_summary","arguments":{"month":"2026-12"}}}' |
  jq -e '.result.structuredContent | .sampleData and .month == "2026-12" and .currency == "INR" and .netMinor == 40000' >/dev/null

printf 'Sample MCP initialization, discovery, and tool call passed (%s).\n' "$protocol"
