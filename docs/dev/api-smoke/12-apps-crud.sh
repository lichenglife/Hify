#!/usr/bin/env bash
# 应用 CRUD 冒烟(MVP-APP-001):建(chat only)/详情/PATCH/列表/删除。
# 验收:agent 类型 400;chat 201;GET/PATCH/DELETE 正常;软删后 404。
# 前置:01-auth-login.sh + 一个 enabled llm model(setup-llm.sh 已建)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }

# 取一个 enabled llm model id(遍历所有 provider)。
MID=$(curl -sS "$HIFY_API/api/model-providers" -H "Authorization: Bearer $token" \
  | jq -r '[.items[] | .id][]' 2>/dev/null | while read pid; do
      mid=$(curl -sS "$HIFY_API/api/model-providers/$pid" -H "Authorization: Bearer $token" \
        | jq -r --arg p "$pid" '[.models[] | select(.capability=="llm" and .enabled==true)][0].id // empty' 2>/dev/null)
      if [[ -n "$mid" ]]; then echo "$mid"; break; fi
    done)
[[ -n "$MID" ]] || { echo "no enabled llm model; run setup-llm.sh first" >&2; exit 1; }
echo "llm model id=$MID"

section "POST /api/apps (type=agent → expect 400, 仅允许 chat)"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X POST "$HIFY_API/api/apps" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"name\":\"agent-test\",\"type\":\"agent\",\"provider_model_id\":$MID}"

APP_NAME="app-crud-smoke-$(date +%s)"
section "POST /api/apps (type=chat → 201)"
resp=$(curl -sS -X POST "$HIFY_API/api/apps" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"name\":\"$APP_NAME\",\"type\":\"chat\",\"provider_model_id\":$MID,\"description\":\"smoke\",\"system_prompt\":\"你是助手\"}")
echo "$resp" | pretty
appid=$(echo "$resp" | jq -r '.id')
echo "app id=$appid"

section "GET /api/apps/$appid (detail)"
curl -sSf "$HIFY_API/api/apps/$appid" -H "Authorization: Bearer $token" | pretty

section "PATCH /api/apps/$appid (rename + publish)"
curl -sSf -X PATCH "$HIFY_API/api/apps/$appid" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"name":"app-crud-renamed","published":true}' | pretty

section "GET /api/apps?type=chat (list, 含 renamed)"
curl -sSf "$HIFY_API/api/apps?type=chat" -H "Authorization: Bearer $token" \
  | jq -r '.items | length as $n | "chat app 数: \($n), 含 renamed: \([.[] | select(.name=="app-crud-renamed")] | length > 0)"'

section "DELETE /api/apps/$appid → 204"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X DELETE "$HIFY_API/api/apps/$appid" \
  -H "Authorization: Bearer $token"

section "GET /api/apps/$appid (已软删 → 404)"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" "$HIFY_API/api/apps/$appid" \
  -H "Authorization: Bearer $token"
