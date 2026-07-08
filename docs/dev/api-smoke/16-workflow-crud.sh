#!/usr/bin/env bash
# Workflow CRUD + 版本冒烟(MVP-WF-001):建 app/workflow/版本/发布/列表。
# 验收:workflow DSL 存 JSONB;版本化 draft/active/archived;CRUD 权限 owner/admin。
# 前置:01-auth-login.sh + setup-llm.sh(需 enabled llm model)。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }

# 取 enabled llm model(遍历 provider)。
MID=$(curl -sS "$HIFY_API/api/model-providers" -H "Authorization: Bearer $token" \
  | jq -r '[.items[] | .id][]' 2>/dev/null | while read pid; do
      mid=$(curl -sS "$HIFY_API/api/model-providers/$pid" -H "Authorization: Bearer $token" \
        | jq -r '[.models[] | select(.capability=="llm" and .enabled==true)][0].id // empty' 2>/dev/null)
      if [[ -n "$mid" ]]; then echo "$mid"; break; fi
    done)
[[ -n "$MID" ]] || { echo "no enabled llm model; run setup-llm.sh first" >&2; exit 1; }
echo "llm model id=$MID"

section "POST /api/apps (type=workflow -> 201)"
appresp=$(curl -sS -X POST "$HIFY_API/api/apps" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"name\":\"wf-app-$(date +%s)\",\"type\":\"workflow\",\"provider_model_id\":$MID}")
appid=$(echo "$appresp" | jq -r '.id')
echo "workflow app id=$appid"

section "POST /api/workflows (建工作流)"
wfresp=$(curl -sS -X POST "$HIFY_API/api/workflows" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d "{\"app_id\":$appid,\"name\":\"wf-smoke-$(date +%s)\",\"description\":\"smoke\"}")
wfid=$(echo "$wfresp" | jq -r '.id')
echo "$wfid" > "$SMOKE_DIR/.wf_id"
echo "workflow id=$wfid"

section "GET /api/workflows/$wfid (详情,含 v1 空 DSL)"
curl -sSf "$HIFY_API/api/workflows/$wfid" -H "Authorization: Bearer $token" | jq '{latest_version, active_version, dsl_nodes: (.dsl.nodes|length)}'

section "POST /api/workflows/$wfid/versions (存版本:开始->LLM->结束)"
DSL='{"nodes":[{"id":"start","type":"start","data":{}},{"id":"llm1","type":"llm","data":{"model_id":'"$MID"',"prompt":"总结:{{start.input}}"}},{"id":"end","type":"end","data":{}}],"edges":[{"source":"start","target":"llm1"},{"source":"llm1","target":"end"}]}'
vresp=$(curl -sS -X POST "$HIFY_API/api/workflows/$wfid/versions" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d "{\"dsl\":$DSL}")
version=$(echo "$vresp" | jq -r '.version')
echo "新版本 v$version status=$(echo "$vresp" | jq -r '.status')"

section "POST /api/workflows/$wfid/versions/$version/publish (发布)"
curl -sSf -X POST "$HIFY_API/api/workflows/$wfid/versions/$version/publish" -H "Authorization: Bearer $token" | jq '{version, status}'

section "GET /api/workflows (列表,含新建)"
curl -sSf "$HIFY_API/api/workflows" -H "Authorization: Bearer $token" | jq '.items | length as $n | "数量: \($n)"'

section "POST /api/workflows/$wfid/runs (运行,WF-002 引擎执行 start->llm->end)"
runresp=$(curl -sS -X POST "$HIFY_API/api/workflows/$wfid/runs" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{"inputs":{"input":"用一句话介绍 Hify"}}')
runid=$(echo "$runresp" | jq -r '.id')
echo "run id=$runid"
echo "(等引擎异步执行...)"
sleep 8
section "GET /api/workflow-runs/$runid (运行结果)"
curl -sSf "$HIFY_API/api/workflow-runs/$runid" -H "Authorization: Bearer $token" | jq '{status, outputs, steps: [.steps[] | {node_id, node_type, status}]}'
