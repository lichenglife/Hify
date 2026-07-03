#!/usr/bin/env bash
# 创建 chat app(admin)。复用 04 的 provider,从中取第一个 llm model 的 id。
# 验收:POST /api/apps 201(响应含 provider_model_id);GET /api/apps?type=chat 200 含新建 app。
# 依赖:01-auth-login.sh(取 token)、04-provider-create.sh(取 .provider_id)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
if [[ -z "$token" ]]; then
  echo "no token; run 01-auth-login.sh first" >&2
  exit 1
fi
if [[ ! -f "$SMOKE_DIR/.provider_id" ]]; then
  echo "no .provider_id; run 04-provider-create.sh first" >&2
  exit 1
fi
pid=$(cat "$SMOKE_DIR/.provider_id")

section "GET /api/model-providers/$pid (取 llm model id)"
resp=$(curl -sSf "$HIFY_API/api/model-providers/$pid" -H "Authorization: Bearer $token")
echo "$resp" | pretty
if command -v jq >/dev/null 2>&1; then
  model_id=$(echo "$resp" | jq -r '.models[] | select(.capability=="llm") | .id' | head -1)
else
  model_id=$(echo "$resp" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*"capability"[[:space:]]*:[[:space:]]*"llm".*/\1/p' | head -1)
fi
if [[ -z "$model_id" ]]; then
  echo "no llm model under provider $pid" >&2
  exit 1
fi
echo "model_id=$model_id"

APP_NAME="smoke-chat-$(date +%s)"
section "POST /api/apps (create chat app)"
resp=$(curl -sS -X POST "$HIFY_API/api/apps" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$APP_NAME\",\"type\":\"chat\",\"provider_model_id\":$model_id,\"system_prompt\":\"你是 Hify 助手,简洁回答\"}")
echo "$resp" | pretty
if command -v jq >/dev/null 2>&1; then
  app_id=$(echo "$resp" | jq -r '.id // empty')
else
  app_id=$(echo "$resp" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
fi
if [[ -z "$app_id" ]]; then
  echo "create app failed" >&2
  exit 1
fi
echo "$app_id" > "$SMOKE_DIR/.app_id"
echo "app id=$app_id saved"

section "GET /api/apps?type=chat"
curl -sSf "$HIFY_API/api/apps?type=chat" -H "Authorization: Bearer $token" | pretty
