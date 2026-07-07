#!/usr/bin/env bash
# setup-llm.sh:确保阶段0 联调所需的真实 LLM provider 就绪。
#
# 从 deployments/.env 读取真实 key,创建(若不存在)两个 provider:
#   1. DeepSeek chat provider + llm model(deepseek-v4-pro)
#   2. 通义 embedding provider + embedding model(text-embedding-v3, dim=1024)
#
# 写入状态文件供后续 smoke 脚本复用:
#   .provider_id / .provider_name        — DeepSeek chat provider
#   .deepseek_model_id / .deepseek_app_id — DeepSeek llm model id(供 06 建 app 用)
#   .tongyi_provider_id / .tongyi_model_id — 通义 embedding provider/model(供 09 建 dataset 用)
#
# 幂等:同名 provider 已存在(409)则查询复用,不重复创建。
set -euo pipefail
source "$(dirname "$0")/lib.sh"

ENV_FILE="${ENV_FILE:-$(cd "$(dirname "$0")/../../.." && pwd)/deployments/.env}"
if [[ ! -f "$ENV_FILE" ]]; then
  echo "env file not found: $ENV_FILE" >&2; exit 1
fi
set -a; . "$ENV_FILE"; set +a

# 从 .env 提取真实配置(容错:变量名可能略有不同,用默认值兜底)。
DEEPSEEK_KEY="${DEEPSEEK_API_KEY:-${DEEPSEEK_KEY:-}}"
DEEPSEEK_URL="${DEEPSEEK_BASE_URL:-https://api.deepseek.com/v1}"
DEEPSEEK_MODEL="${DEEPSEEK_MODEL:-deepseek-v4-pro}"
TONGYI_KEY="${DASHSCOPE_EMBEDDING_API_KEY:-${TONGYI_KEY:-}}"
TONGYI_URL="${DASHSCOPE_EMBEDDING_BASE_URL:-}"
TONGYI_MODEL="${DASHSCOPE_EMBEDDING_MODEL:-text-embedding-v3}"
TONGYI_DIM="${DASHSCOPE_EMBEDDING_DIM:-1024}"

token=$(load_token)
[[ -n "$token" ]] || { echo "no token; run 01-auth-login.sh first" >&2; exit 1; }

# ensure_provider NAME TYPE BASE_URL API_KEY → echo provider id(复用或新建)
ensure_provider() {
  local name="$1" type="$2" url="$3" key="$4"
  # 查现有
  local existing
  existing=$(curl -sS "$HIFY_API/api/model-providers" -H "Authorization: Bearer $token" \
    | jq -r --arg n "$name" '.items[] | select(.name==$n) | .id' 2>/dev/null | head -1 || true)
  if [[ -n "$existing" ]]; then
    echo "$existing"; return
  fi
  local resp
  resp=$(curl -sS -X POST "$HIFY_API/api/model-providers" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d "{\"name\":\"$name\",\"type\":\"$type\",\"base_url\":\"$url\",\"api_key\":\"$key\"}")
  echo "$resp" | jq -r '.id' 2>/dev/null
}

# ensure_model PID MODEL_NAME CAPABILITY [EMBEDDING_DIM] → echo model id
ensure_model() {
  local pid="$1" mname="$2" cap="$3" dim="${4:-}"
  local existing
  existing=$(curl -sS "$HIFY_API/api/model-providers/$pid" -H "Authorization: Bearer $token" \
    | jq -r --arg n "$mname" --arg c "$cap" '.models[] | select(.model_name==$n and .capability==$c) | .id' 2>/dev/null | head -1 || true)
  if [[ -n "$existing" ]]; then
    echo "$existing"; return
  fi
  local body="{\"model_name\":\"$mname\",\"capability\":\"$cap\""
  [[ -n "$dim" ]] && body+=",\"embedding_dim\":$dim"
  body+=",\"is_default\":true}"
  curl -sS -X POST "$HIFY_API/api/model-providers/$pid/models" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d "$body" | jq -r '.id' 2>/dev/null
}

section "setup: DeepSeek chat provider"
DS_NAME="deepseek-stage0"
if [[ -n "$DEEPSEEK_KEY" ]]; then
  ds_pid=$(ensure_provider "$DS_NAME" "openai_compat" "$DEEPSEEK_URL" "$DEEPSEEK_KEY")
  ds_mid=$(ensure_model "$ds_pid" "$DEEPSEEK_MODEL" "llm")
else
  # .env 无 DeepSeek key(此前直接经 API 写入 DB)→ 查现有 openai_compat llm provider 复用。
  echo "DEEPSEEK key not in .env, reuse existing llm provider from DB"
  ds_pid=$(curl -sS "$HIFY_API/api/model-providers" -H "Authorization: Bearer $token" \
    | jq -r '[.items[] | select(.type=="openai_compat" and .enabled==true)][0].id // empty' 2>/dev/null || true)
  [[ -n "$ds_pid" ]] || { echo "no openai_compat provider in DB; set DEEPSEEK_API_KEY in .env" >&2; exit 1; }
  ds_mid=$(curl -sS "$HIFY_API/api/model-providers/$ds_pid" -H "Authorization: Bearer $token" \
    | jq -r '[.models[] | select(.capability=="llm" and .enabled==true)][0].id // empty' 2>/dev/null || true)
  [[ -n "$ds_mid" ]] || { echo "no llm model under provider $ds_pid; create one via provider API" >&2; exit 1; }
fi
echo "deepseek provider id=$ds_pid model id=$ds_mid"
echo "$ds_pid" > "$SMOKE_DIR/.provider_id"
echo "$DS_NAME" > "$SMOKE_DIR/.provider_name"
echo "$ds_mid" > "$SMOKE_DIR/.deepseek_model_id"
# 11-rag-chat-stream 读 .deepseek_app_id(由 06 建 app 时写 .app_id,run-all 衔接)

section "setup: 通义 embedding provider"
[[ -n "$TONGYI_KEY" ]] || { echo "TONGYI embedding key missing in .env" >&2; exit 1; }
[[ -n "$TONGYI_URL" ]] || { echo "TONGYI base_url missing in .env" >&2; exit 1; }
TY_NAME="tongyi-embed-stage0"
ty_pid=$(ensure_provider "$TY_NAME" "openai_compat" "$TONGYI_URL" "$TONGYI_KEY")
echo "tongyi provider id=$ty_pid"
ty_mid=$(ensure_model "$ty_pid" "$TONGYI_MODEL" "embedding" "$TONGYI_DIM")
echo "tongyi embedding model id=$ty_mid"
echo "$ty_pid" > "$SMOKE_DIR/.tongyi_provider_id"
echo "$ty_mid" > "$SMOKE_DIR/.tongyi_model_id"

echo "✓ LLM providers ready (deepseek chat + tongyi embedding)"
