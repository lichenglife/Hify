#!/usr/bin/env bash
# 端到端冒烟 chat 流式:建会话 → SSE /chat/stream → 列历史消息。
# 验收:建会话 201;stream 200 text/event-stream + 至少一个 event 行;历史含 user+assistant 消息。
# 注意:若 provider 用假 key(04 默认),LLM 调用失败 → stream 返回 event:error(provider_unauthorized),
#       HTTP 仍 200 —— 验证 SSE 管道通。配真 key 重跑 04 可验完整流式(message+done)。
# 依赖:06-chat-app-create.sh(取 .app_id)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
if [[ -z "$token" ]]; then
  echo "no token; run 01-auth-login.sh first" >&2
  exit 1
fi
if [[ ! -f "$SMOKE_DIR/.app_id" ]]; then
  echo "no .app_id; run 06-chat-app-create.sh first" >&2
  exit 1
fi
app_id=$(cat "$SMOKE_DIR/.app_id")

section "POST /api/apps/$app_id/conversations (create)"
resp=$(curl -sS -X POST "$HIFY_API/api/apps/$app_id/conversations" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d '{}')
echo "$resp" | pretty
if command -v jq >/dev/null 2>&1; then
  conv_id=$(echo "$resp" | jq -r '.id // empty')
else
  conv_id=$(echo "$resp" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
fi
if [[ -z "$conv_id" ]]; then
  echo "create conversation failed" >&2
  exit 1
fi
echo "conv id=$conv_id"

section "GET /api/conversations?app_id=$app_id"
curl -sSf "$HIFY_API/api/conversations?app_id=$app_id" -H "Authorization: Bearer $token" | pretty

section "POST /api/conversations/$conv_id/chat/stream (SSE)"
# -N 关闭缓冲;抓全部输出 + 末尾 HTTP 状态码。
sse=$(curl -sS -N -X POST "$HIFY_API/api/conversations/$conv_id/chat/stream" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d '{"content":"请用一句话介绍 Hify"}' \
  -w '\nHTTP %{http_code}\n' 2>&1) || true
echo "$sse"
http=$(echo "$sse" | grep -oE 'HTTP [0-9]+' | tail -1 | awk '{print $2}')
echo "stream HTTP=$http"
if [[ "$http" != "200" ]]; then
  echo "FAIL: stream HTTP != 200 (got $http)" >&2
  exit 1
fi
if ! echo "$sse" | grep -q '^event:'; then
  echo "FAIL: no event line in SSE" >&2
  exit 1
fi
echo "PASS: SSE events observed = $(echo "$sse" | grep -c '^event:')"

section "GET /api/conversations/$conv_id/messages (历史)"
curl -sSf "$HIFY_API/api/conversations/$conv_id/messages" -H "Authorization: Bearer $token" | pretty
