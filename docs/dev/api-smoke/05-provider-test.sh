#!/usr/bin/env bash
# 测试连接 + 软删除 + 软删后 name 占用。
# 依赖 04-provider-create.sh 写入的 .provider_id。
# 验收:test 返回 200 {ok:false,...}(指向不存在的端点必然失败);
#       DELETE 204;同名重建 409。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
pid_file="$SMOKE_DIR/.provider_id"
name_file="$SMOKE_DIR/.provider_name"
if [[ ! -f "$pid_file" ]]; then
  echo "no .provider_id; run 04-provider-create.sh first" >&2
  exit 1
fi
pid=$(cat "$pid_file")
pname=$(cat "$name_file" 2>/dev/null || echo "smoke-provider")

section "POST /api/model-providers/:id/test (connectivity)"
curl -sS -X POST "$HIFY_API/api/model-providers/$pid/test" \
  -H "Authorization: Bearer $token" | pretty

section "DELETE /api/model-providers/:id (soft delete)"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X DELETE "$HIFY_API/api/model-providers/$pid" \
  -H "Authorization: Bearer $token"

section "POST /api/model-providers (recreate same name → expect 409 conflict)"
curl -sS -o /dev/null -w "HTTP %{http_code}\n" -X POST "$HIFY_API/api/model-providers" \
  -H "Authorization: Bearer $token" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"$pname\",\"type\":\"openai_compat\",\"base_url\":\"https://api.openai.com/v1\",\"api_key\":\"sk-test12345678\"}"

rm -f "$pid_file" "$name_file"
