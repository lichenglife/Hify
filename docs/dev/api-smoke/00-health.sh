#!/usr/bin/env bash
# 健康检查：无需鉴权。
# 验收：HTTP 200，包含 service/status/db/redis 字段。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

section "GET /api/health"
curl -sSf "$HIFY_API/api/health" | pretty