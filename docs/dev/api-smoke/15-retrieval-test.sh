#!/usr/bin/env bash
# 知识库检索调试冒烟(MVP-RAG-004):POST /datasets/:id/retrieval-test。
# 验收:输入 query 返回命中 chunk(content/score/filename);owner/admin 可调。
# 前置:01-auth-login.sh + .rag_dataset_id(09,需有文档)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }
DSID_FILE="$SMOKE_DIR/.rag_dataset_id"
[[ -f "$DSID_FILE" ]] || { echo "no .rag_dataset_id; run 09 + 10 first" >&2; exit 1; }
DSID=$(cat "$DSID_FILE")

QUERY="${QUERY:-退款}"
section "POST /api/datasets/$DSID/retrieval-test (query=$QUERY)"
curl -sS -X POST "$HIFY_API/api/datasets/$DSID/retrieval-test" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"query\":\"$QUERY\"}" | jq '.hits | length as $n | "命中数: \($n)", (.[] | "  [\(.score|.*10000|round/10000)] \(.filename): \(.content[0:50])...")'
