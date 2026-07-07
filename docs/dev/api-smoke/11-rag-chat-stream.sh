#!/usr/bin/env bash
# RAG 对话:选 dataset 后提问,验证回答基于资料(非自由发挥)。
# 验收:SSE event:message 流式 + event:done;回答含资料关键词;消息入库。
# 前置:.rag_dataset_id(09)、.deepseek_app_id(06)。
#
# 注意:阶段0 检索无独立 API(P0-RAG-007 是 repo 内部),经 chat stream 间接验证召回。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token" >&2; exit 1; }
DSID_FILE="$SMOKE_DIR/.rag_dataset_id"
APPID_FILE="$SMOKE_DIR/.deepseek_app_id"
[[ -f "$DSID_FILE" ]] || { echo "no .rag_dataset_id; run 09 first" >&2; exit 1; }
[[ -f "$APPID_FILE" ]] || { echo "no .deepseek_app_id; run 06 first" >&2; exit 1; }
DSID=$(cat "$DSID_FILE")
APPID=$(cat "$APPID_FILE")

# 每次新会话(避免空 assistant 历史触发 DeepSeek 400,见 joint-004 已知问题)。
section "POST /api/apps/$APPID/conversations (new)"
conv=$(curl -sS -X POST "$HIFY_API/api/apps/$APPID/conversations" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{}')
if command -v jq >/dev/null 2>&1; then
  convid=$(echo "$conv" | jq -r '.id // empty')
else
  convid=$(echo "$conv" | sed -n 's/.*"id"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p' | head -1)
fi
echo "conv id=$convid"

QUERY="${QUERY:-退款流程是什么?}"
section "POST /api/conversations/$convid/chat/stream (RAG, dataset_ids=[$DSID])"
echo "query: $QUERY"
echo "--- SSE 流(拼接 delta) ---"
curl -sN -X POST "$HIFY_API/api/conversations/$convid/chat/stream" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"content\":\"$QUERY\",\"dataset_ids\":[$DSID]}" | \
  python3 -c "
import sys, json
text=''; done=None; err=None
for line in sys.stdin:
    line=line.strip()
    if line.startswith('event:'):
        ev=line.split(':',1)[1].strip()
    elif line.startswith('data:'):
        try:
            d=json.loads(line[5:])
            if 'delta' in d: text+=d['delta']
            if 'tokens' in d: done=d
            if 'code' in d and 'message' in d and 'delta' not in d and 'tokens' not in d: err=d
        except: pass
print(text)
print('---')
if done: print('done tokens:', done)
if err: print('ERROR:', err)
"
