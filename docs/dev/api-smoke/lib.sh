#!/usr/bin/env bash
# Hify 阶段 0 API 冒烟脚本通用库。
# 提供 base URL、token 缓存、JSON pretty 等 helper。
# 禁止把真实密钥写入这里；用环境变量传入。

set -euo pipefail

HIFY_API="${HIFY_API:-http://127.0.0.1:8080}"
HIFY_USERNAME="${HIFY_USERNAME:-admin}"
HIFY_PASSWORD="${HIFY_PASSWORD:-admin123}"

SMOKE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TOKEN_FILE="$SMOKE_DIR/.token"

# 输出带颜色的 section 标题，方便在 CI 日志里定位。
section() {
  printf '\n\033[1;34m▶ %s\033[0m\n' "$*"
}

# 读取已保存的 token；不存在则返回空。
load_token() {
  if [[ -f "$TOKEN_FILE" ]]; then
    cat "$TOKEN_FILE"
  else
    echo ""
  fi
}

# 把 token 写入缓存文件。
save_token() {
  printf '%s' "$1" > "$TOKEN_FILE"
}

# pretty-print JSON 响应。
pretty() {
  if command -v jq >/dev/null 2>&1; then
    jq .
  else
    cat
  fi
}