#!/usr/bin/env bash
# run-all.sh:阶段 0 API 冒烟集合总跑脚本(P0-QA-001)。
#
# 顺序执行 00→11(跳过 08-llm-chat.sh:含真 key,gitignored,已被 04+06+07+11 真实流程覆盖),
# 复现阶段 0 后端闭环:health → auth → me → provider → chat app → SSE 流式 →
#                     dataset → 上传 → RAG 对话。
#
# 前置:
#   - 后端运行中(:8080 健康);make dev-backend 或 /tmp/hify-server
#   - deployments/.env 含真实 DeepSeek + 通义 key(setup-llm.sh 读取)
#
# 用法:
#   bash docs/dev/api-smoke/run-all.sh           # 全跑
#   bash docs/dev/api-smoke/run-all.sh -v        # 详细(各脚本完整输出)
#   bash docs/dev/api-smoke/run-all.sh --skip-setup  # 跳过 setup-llm(用已有 provider)
set -euo pipefail
cd "$(dirname "$0")"
source ./lib.sh

VERBOSE=0
SKIP_SETUP=0
for arg in "$@"; do
  case "$arg" in
    -v|--verbose) VERBOSE=1 ;;
    --skip-setup) SKIP_SETUP=1 ;;
  esac
done

# 全跑任一脚本失败 → 终止并报错(set -e)。
run() {
  local script="$1"
  section "▶ $script"
  if [[ "$VERBOSE" -eq 1 ]]; then
    bash "$script"
  else
    bash "$script" > /tmp/hify-smoke-"$script".log 2>&1 && tail -3 /tmp/hify-smoke-"$script".log
  fi
  echo "  ✓ $script"
}

section "阶段 0 API 冒烟集合(P0-QA-001)"
echo "API: $HIFY_API  用户: $HIFY_USERNAME"

run 00-health.sh
run 01-auth-login.sh

if [[ "$SKIP_SETUP" -eq 0 ]]; then
  run setup-llm.sh
fi

run 02-me.sh
run 03-provider-list.sh
# 04 用 setup-llm 已建的真实 DeepSeek provider;跳过 04 避免重复建(04 是 standalone demo)
# 但 04 验证"创建+挂模型+密文"契约,仍跑(用时间戳名,不影响 setup 复用的 stage0 provider)
run 04-provider-create.sh
run 05-provider-test.sh
run 06-chat-app-create.sh
# 06 写 .app_id;11 读 .deepseek_app_id。衔接:复制 .app_id → .deepseek_app_id
cp -f .app_id .deepseek_app_id 2>/dev/null || true
run 07-chat-stream.sh
run 09-dataset-create.sh
run 10-doc-upload.sh
run 11-rag-chat-stream.sh
run 12-apps-crud.sh
run 13-app-preview.sh
run 14-app-datasets.sh
run 15-retrieval-test.sh
run 16-workflow-crud.sh
run 17-mcp-discover-call.sh
run 18-agent-fc.sh
run 19-rag-parser.sh

section "✓ 阶段 0 API 冒烟集合全部通过"
echo "复现路径:health → auth → me → provider(config+test) → chat app → SSE 流式 →"
echo "          dataset → 上传 embedding → RAG 对话 → 应用 CRUD → Prompt 调试 → 绑定知识库"
echo ""
echo "脚本顺序:00 01 setup-llm 02 03 04 05 06 07 09 10 11 12 13 14 15 16 17 18 19(跳过 08:真 key 已 gitignore)"
