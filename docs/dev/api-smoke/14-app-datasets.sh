#!/usr/bin/env bash
# 应用绑定知识库冒烟(MVP-APP-003):PUT/GET /apps/:id/datasets + 聊天默认检索。
# 验收:绑定后聊天不传 dataset_ids 自动用 app 绑定;PUT 空数组解绑。
# 前置:01-auth-login.sh + .app_id(06)+ .rag_dataset_id(09)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }
APPID_FILE="$SMOKE_DIR/.app_id"; DSID_FILE="$SMOKE_DIR/.rag_dataset_id"
[[ -f "$APPID_FILE" ]] || { echo "no .app_id; run 06 first" >&2; exit 1; }
[[ -f "$DSID_FILE" ]] || { echo "no .rag_dataset_id; run 09 first" >&2; exit 1; }
APPID=$(cat "$APPID_FILE"); DSID=$(cat "$DSID_FILE")

section "GET /api/apps/$APPID/datasets (初始空)"
curl -sSf "$HIFY_API/api/apps/$APPID/datasets" -H "Authorization: Bearer $token" | pretty

section "PUT /api/apps/$APPID/datasets (绑定 [$DSID])"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X PUT "$HIFY_API/api/apps/$APPID/datasets" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"dataset_ids\":[$DSID]}"

section "GET /api/apps/$APPID/datasets (应含 $DSID)"
curl -sSf "$HIFY_API/api/apps/$APPID/datasets" -H "Authorization: Bearer $token" | pretty

section "聊天默认检索(不传 dataset_ids,应自动用 app 绑定)"
conv=$(curl -sS -X POST "$HIFY_API/api/apps/$APPID/conversations" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{}')
convid=$(echo "$conv" | jq -r '.id')
echo "conv id=$convid"
echo "query: 退款流程是什么?"
echo "--- SSE 流(拼接 delta) ---"
curl -sN -X POST "$HIFY_API/api/conversations/$convid/chat/stream" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"content":"退款流程是什么?"}' | \
  python3 -c "
import sys, json
text=''
for line in sys.stdin:
    line=line.strip()
    if line.startswith('data:'):
        try:
            d=json.loads(line[5:])
            if 'delta' in d: text+=d['delta']
        except: pass
print(text[:200])
"

section "PUT 空数组(解绑全部)"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X PUT "$HIFY_API/api/apps/$APPID/datasets" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{"dataset_ids":[]}'
curl -sSf "$HIFY_API/api/apps/$APPID/datasets" -H "Authorization: Bearer $token" | pretty
