#!/usr/bin/env bash
# 本地开发启动后端:
#   1. source deployments/.env(LLM_KEY_ENCRYPTION_KEY 等秘密,gitignored)
#   2. 动态取 Postgres/Redis 容器 IP(防漂移),覆盖 DATABASE_URL/REDIS_URL
#   3. cd backend && go run ./cmd/server
#
# 前端另开终端:cd web && VITE_USE_MOCK=false pnpm dev
# 依赖:docker 容器 deployments-postgres-1 / deployments-redis-1 已起(docker compose up -d)。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# 1. 加载本地 .env
if [[ -f "$SCRIPT_DIR/.env" ]]; then
  set -a; . "$SCRIPT_DIR/.env"; set +a
else
  echo "WARN: $SCRIPT_DIR/.env 不存在;LLM_KEY_ENCRYPTION_KEY 未设置,创建 provider 会 503" >&2
fi

# 2. 动态取容器 IP(防漂移)
PG_IP=$(docker inspect deployments-postgres-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}' 2>/dev/null || echo 127.0.0.1)
RD_IP=$(docker inspect deployments-redis-1 --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}' 2>/dev/null || echo 127.0.0.1)
export DATABASE_URL="postgres://hify:hify@${PG_IP}:5432/hify?sslmode=disable"
export REDIS_URL="redis://${RD_IP}:6379"
echo "INFO: DATABASE_URL=@${PG_IP}:5432  REDIS_URL=@${RD_IP}:6379  LLM_KEY_ENCRYPTION_KEY=${LLM_KEY_ENCRYPTION_KEY:+set}"

# 3. 启动后端
cd "$SCRIPT_DIR/../backend"
exec go run ./cmd/server
