#!/usr/bin/env bash
# MCP server 配置 + 工具发现 + 调用冒烟(MVP-MCP-001/002)。
# 前置:mock MCP server 在跑(order :9001 / ticket :9002)。
#   go run ./cmd/mcp-servers/order &
#   go run ./cmd/mcp-servers/ticket &
# 验收:配置 server -> discover 发现工具 -> call 调用工具拿结果。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }

ORDER_URL="${ORDER_URL:-http://localhost:9001/sse}"
TICKET_URL="${TICKET_URL:-http://localhost:9002/sse}"
TS="$(date +%s)"

section "POST /api/mcp-servers (配置 order server)"
resp=$(curl -sS -X POST "$HIFY_API/api/mcp-servers" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"name\":\"order-service-smoke-$TS\",\"transport\":\"sse\",\"url\":\"$ORDER_URL\",\"enabled\":true}")
echo "$resp" | pretty
sid=$(echo "$resp" | jq -r '.id')
echo "order server id=$sid"

section "POST /api/mcp-servers/$sid/discover (发现工具)"
dresp=$(curl -sS -X POST "$HIFY_API/api/mcp-servers/$sid/discover" -H "Authorization: Bearer $token")
echo "$dresp" | jq '.items | length as $n | "发现工具数: \($n)", (.[] | "  \(.id) \(.name): \(.description[0:30])")'
query_tool_id=$(echo "$dresp" | jq -r '[.items[] | select(.name=="query_order")][0].id')

section "POST /api/mcp-servers/$sid/tools/$query_tool_id/call (调用 query_order)"
curl -sS -X POST "$HIFY_API/api/mcp-servers/$sid/tools/$query_tool_id/call" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"arguments":{"order_id":"12345"}}' | jq '{result, is_error}'

section "配置 ticket server + 发现 + 查工单"
tresp=$(curl -sS -X POST "$HIFY_API/api/mcp-servers" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"name\":\"ticket-service-smoke-$TS\",\"transport\":\"sse\",\"url\":\"$TICKET_URL\",\"enabled\":true}")
tsid=$(echo "$tresp" | jq -r '.id')
tdresp=$(curl -sS -X POST "$HIFY_API/api/mcp-servers/$tsid/discover" -H "Authorization: Bearer $token")
query_ticket_id=$(echo "$tdresp" | jq -r '[.items[] | select(.name=="query_ticket")][0].id')
curl -sS -X POST "$HIFY_API/api/mcp-servers/$tsid/tools/$query_ticket_id/call" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"arguments":{"ticket_id":"T0001"}}' | jq '{result, is_error}'

echo ""
echo "✓ MCP 全链路通:配置 server -> 发现工具 -> 调用拿结果"
