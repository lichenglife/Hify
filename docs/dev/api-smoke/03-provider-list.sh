#!/usr/bin/env bash
# 列出模型供应商(需先 01-auth-login.sh 拿 token)。
# 验收:HTTP 200,返回 {items:[...]}。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
if [[ -z "$token" ]]; then
  echo "no token; run 01-auth-login.sh first" >&2
  exit 1
fi

section "GET /api/model-providers"
curl -sSf "$HIFY_API/api/model-providers" \
  -H "Authorization: Bearer $token" | pretty
