#!/usr/bin/env bash
# 创建模型供应商 + 挂一个 LLM 模型。写入 .provider_id 供后续脚本复用。
# 验收:POST 201(响应不含 api_key);挂模型 201;DB 存密文不含明文。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
if [[ -z "$token" ]]; then
  echo "no token; run 01-auth-login.sh first" >&2
  exit 1
fi

PROVIDER_NAME="${PROVIDER_NAME:-smoke-provider-$(date +%s)}"
BASE_URL="${BASE_URL:-https://api.openai.com/v1}"
API_KEY="${API_KEY:-sk-smoke-test-key-12345}"

section "POST /api/model-providers (create)"
resp=$(curl -sS -X POST "$HIFY_API/api/model-providers" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$PROVIDER_NAME\",\"type\":\"openai_compat\",\"base_url\":\"$BASE_URL\",\"api_key\":\"$API_KEY\"}")
echo "$resp" | pretty

if command -v jq >/dev/null 2>&1; then
  pid=$(echo "$resp" | jq -r '.id // empty')
else
  pid=$(echo "$resp" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
fi
if [[ -z "$pid" ]]; then
  echo "create failed: no id" >&2
  exit 1
fi
echo "$pid" > "$SMOKE_DIR/.provider_id"
echo "$PROVIDER_NAME" > "$SMOKE_DIR/.provider_name"
echo "provider id=$pid name=$PROVIDER_NAME saved"

section "POST /api/model-providers/:id/models (create llm model)"
curl -sS -X POST "$HIFY_API/api/model-providers/$pid/models" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d '{"model_name":"gpt-4o-mini","capability":"llm","context_window":128000,"is_default":true}' | pretty

section "POST /api/model-providers/:id/models (embedding without dim → expect 400)"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X POST "$HIFY_API/api/model-providers/$pid/models" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d '{"model_name":"bad-embed","capability":"embedding"}'

section "GET /api/model-providers/:id (detail with models)"
curl -sSf "$HIFY_API/api/model-providers/$pid" \
  -H "Authorization: Bearer $token" | pretty
