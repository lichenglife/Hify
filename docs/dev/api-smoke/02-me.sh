#!/usr/bin/env bash
# 当前用户：使用 01-auth-login.sh 缓存的 token。
# 验收：HTTP 200，返回 id/username/role，且不含 password_hash。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
if [[ -z "$token" ]]; then
  echo "no token; run 01-auth-login.sh first" >&2
  exit 1
fi

section "GET /api/me"
curl -sSf "$HIFY_API/api/me" \
  -H "Authorization: Bearer $token" | pretty