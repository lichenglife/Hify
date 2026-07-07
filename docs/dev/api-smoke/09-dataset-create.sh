#!/usr/bin/env bash
# 创建知识库 dataset,绑定 embedding 模型。写入 .rag_dataset_id 供后续脚本复用。
# 验收:POST 201;embedding_dim 由 service 从 model 取(前端不传);响应含 document_count=0。
# 前置:.tongyi_model_id(由 04-provider-create.sh 类似流程创建 embedding 模型)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
if [[ -z "$token" ]]; then echo "no token; run 01-auth-login.sh first" >&2; exit 1; fi

MID_FILE="$SMOKE_DIR/.tongyi_model_id"
if [[ ! -f "$MID_FILE" ]]; then echo "no .tongyi_model_id; create embedding model first" >&2; exit 1; fi
MID=$(cat "$MID_FILE")

DS_NAME="${DS_NAME:-rag-smoke-$(date +%s)}"

section "POST /api/datasets (create, embedding_model_id=$MID)"
resp=$(curl -sS -X POST "$HIFY_API/api/datasets" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$DS_NAME\",\"description\":\"RAG smoke\",\"embedding_model_id\":$MID}")
echo "$resp" | pretty

if command -v jq >/dev/null 2>&1; then
  dsid=$(echo "$resp" | jq -r '.id // empty')
  dim=$(echo "$resp" | jq -r '.embedding_dim // empty')
else
  dsid=$(echo "$resp" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
  dim=$(echo "$resp" | sed -n 's/.*"embedding_dim"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
fi
if [[ -z "$dsid" ]]; then echo "create failed: no id" >&2; exit 1; fi
echo "$dsid" > "$SMOKE_DIR/.rag_dataset_id"
echo "dataset id=$dsid embedding_dim=$dim saved"

section "GET /api/datasets (list)"
curl -sSf "$HIFY_API/api/datasets" -H "Authorization: Bearer $token" | pretty
