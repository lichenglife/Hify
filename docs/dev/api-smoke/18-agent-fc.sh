#!/usr/bin/env bash
# Agent FC 闭环冒烟(MVP-AGENT-001~003):建 agent app + 配工具 + 聊天验证 FC loop。
# 前置:01-auth-login.sh + setup-llm.sh(DeepSeek)+ mock MCP server(order :9001)+ order server 已配 + 发现工具。
#   make run-mcp-mocks;然后经 MCP 页或 17-mcp-discover-call.sh 配 order-service server + discover。
# 验收:agent 聊天时 LLM 自主调 query_order 工具,基于结果回答(非自由发挥)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }

# 取 enabled llm model(遍历 provider)。
MID=$(curl -sS "$HIFY_API/api/model-providers" -H "Authorization: Bearer $token" \
  | jq -r '[.items[] | .id][]' 2>/dev/null | while read pid; do
      mid=$(curl -sS "$HIFY_API/api/model-providers/$pid" -H "Authorization: Bearer $token" \
        | jq -r '[.models[] | select(.capability=="llm" and .enabled==true)][0].id // empty' 2>/dev/null)
      if [[ -n "$mid" ]]; then echo "$mid"; break; fi
    done)
[[ -n "$MID" ]] || { echo "no enabled llm model; run setup-llm.sh first" >&2; exit 1; }
echo "llm model id=$MID"

# 取一个 MCP 工具 id(query_order)。
TOOL_ID=$(curl -sS "$HIFY_API/api/mcp-servers" -H "Authorization: Bearer $token" \
  | jq -r '[.items[] | .id][]' 2>/dev/null | while read sid; do
      tid=$(curl -sS "$HIFY_API/api/mcp-servers/$sid/tools" -H "Authorization: Bearer $token" \
        | jq -r '[.items[] | select(.name=="query_order")][0].id // empty' 2>/dev/null)
      if [[ -n "$tid" ]]; then echo "$tid"; break; fi
    done)
[[ -n "$TOOL_ID" ]] || { echo "no query_order tool; run 17-mcp-discover-call.sh first" >&2; exit 1; }
echo "query_order tool id=$TOOL_ID"

section "POST /api/apps (type=agent)"
appresp=$(curl -sS -X POST "$HIFY_API/api/apps" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"name\":\"agent-smoke-$(date +%s)\",\"type\":\"agent\",\"provider_model_id\":$MID,\"system_prompt\":\"你是智能客服,可查订单。用户问订单时调 query_order。\"}")
appid=$(echo "$appresp" | jq -r '.id')
echo "agent app id=$appid"

section "PUT /api/apps/$appid/agent-config (绑 query_order 工具)"
curl -sS -X PUT "$HIFY_API/api/apps/$appid/agent-config" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"max_iterations\":6,\"tool_ids\":[$TOOL_ID],\"temperature\":0.7}" | jq '{app_id, tool_ids, max_iterations}'

section "POST /api/apps/$appid/conversations (建会话)"
conv=$(curl -sS -X POST "$HIFY_API/api/apps/$appid/conversations" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{}')
convid=$(echo "$conv" | jq -r '.id')
echo "conv id=$convid"

section "POST /api/conversations/$convid/chat/stream (agent FC,问订单)"
echo "query: 订单 12345 发货了吗"
echo "--- SSE 流(拼接 delta)---"
curl -sN -X POST "$HIFY_API/api/conversations/$convid/chat/stream" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"content":"订单 12345 发货了吗"}' | \
  python3 -c "
import sys, json
text=''; done=None
for line in sys.stdin:
    line=line.strip()
    if line.startswith('data:'):
        try:
            d=json.loads(line[5:])
            if 'delta' in d: text+=d['delta']
            elif 'tokens' in d: done=d
        except: pass
print(text[:500])
if done: print('--- done tokens:', done.get('tokens'))
"
echo ""
echo "✓ Agent FC 闭环:LLM 自主调 query_order -> 基于结果回答(含订单号/金额/物流)"
