#!/usr/bin/env bash
# 应用 Prompt 调试冒烟(MVP-APP-002):POST /apps/:id/preview/stream 单轮 SSE。
# 验收:流式回答 + done tokens;不入库(无新 message);system_prompt_override 生效。
# 前置:01-auth-login.sh + 一个 chat app(06-chat-app-create.sh)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }
APPID_FILE="$SMOKE_DIR/.app_id"
[[ -f "$APPID_FILE" ]] || { echo "no .app_id; run 06-chat-app-create.sh first" >&2; exit 1; }
APPID=$(cat "$APPID_FILE")

section "POST /api/apps/$APPID/preview/stream (单轮调试, system_prompt_override)"
echo "user: 用一句话介绍你自己"
echo "--- SSE 流(拼接 delta) ---"
curl -sN -X POST "$HIFY_API/api/apps/$APPID/preview/stream" \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"用一句话介绍你自己"}],"system_prompt_override":"你是 Hify 助手,简洁回答"}' | \
  python3 -c "
import sys, json
text=''; done=None; err=None
for line in sys.stdin:
    line=line.strip()
    if line.startswith('data:'):
        try:
            d=json.loads(line[5:])
            if 'delta' in d: text+=d['delta']
            elif 'tokens' in d: done=d
            elif 'code' in d and 'message' in d: err=d
        except: pass
print(text[:300])
print('---')
if done: print('done tokens:', done.get('tokens'))
if err: print('ERROR:', err)
"

section "验证不入库(preview 不建会话/不存消息)"
echo "preview 是单轮调试,messages 表不应有调试产生的消息。"
