#!/usr/bin/env bash
# 登录并缓存 token。
# 验收：HTTP 200，返回 access_token；写入 .token 文件。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

section "POST /api/auth/login"

resp=$(curl -sS -X POST "$HIFY_API/api/auth/login" \
  -H 'Content-Type: application/json' \
  -d "{\"username\":\"$HIFY_USERNAME\",\"password\":\"$HIFY_PASSWORD\"}")

echo "$resp" | pretty

if command -v jq >/dev/null 2>&1; then
  token=$(echo "$resp" | jq -r '.access_token // empty')
else
  # 退化方案：用 sed 抽取 access_token，仅在 jq 缺失时使用。
  token=$(echo "$resp" | sed -n 's/.*"access_token"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
fi

if [[ -z "$token" ]]; then
  echo "login failed: token not present" >&2
  exit 1
fi

save_token "$token"
echo "token saved to $TOKEN_FILE"