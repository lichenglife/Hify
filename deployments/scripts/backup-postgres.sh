#!/usr/bin/env bash
# Hify Postgres 备份脚本(MVP-OPS-002)。
# 每日 pg_dump -Fc 到本地磁盘,保留 7 天。
#
# 用法:
#   ./deployments/scripts/backup-postgres.sh
#   或经 crontab:0 2 * * * cd /path/Hify && bash deployments/scripts/backup-postgres.sh
#
# 环境变量(可从 deployments/.env source):
#   POSTGRES_HOST / POSTGRES_PORT / POSTGRES_USER / POSTGRES_PASSWORD / POSTGRES_DB
#   BACKUP_DIR(默认 deployments/backups)
#   RETAIN_DAYS(默认 7)
set -euo pipefail

# 默认值(可被环境变量覆盖)。
POSTGRES_HOST="${POSTGRES_HOST:-127.0.0.1}"
POSTGRES_PORT="${POSTGRES_PORT:-5432}"
POSTGRES_USER="${POSTGRES_USER:-hify}"
POSTGRES_DB="${POSTGRES_DB:-hify}"
BACKUP_DIR="${BACKUP_DIR:-$(cd "$(dirname "$0")/.." && pwd)/backups}"
RETAIN_DAYS="${RETAIN_DAYS:-7}"

# 动态取容器 IP(若用 docker compose postgres;否则用 POSTGRES_HOST)。
if [[ -z "${POSTGRES_PASSWORD:-}" ]]; then
  echo "POSTGRES_PASSWORD 未设置,请先 source deployments/.env" >&2
  exit 1
fi

mkdir -p "$BACKUP_DIR"

# 文件名:hify_YYYYMMDD_HHMMSS.dump(custom 格式,支持并行恢复)。
TS="$(date +%Y%m%d_%H%M%S)"
FILE="$BACKUP_DIR/hify_${TS}.dump"

echo "备份 $POSTGRES_DB -> $FILE"
PGPASSWORD="$POSTGRES_PASSWORD" pg_dump \
  -h "$POSTGRES_HOST" -p "$POSTGRES_PORT" -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -Fc -f "$FILE"

# 清理超过 RETAIN_DAYS 天的备份。
echo "清理 ${RETAIN_DAYS} 天前的旧备份..."
find "$BACKUP_DIR" -name "hify_*.dump" -mtime +"$RETAIN_DAYS" -delete

echo "✓ 备份完成。当前备份列表:"
ls -lh "$BACKUP_DIR"/hify_*.dump 2>/dev/null | tail -5

cat <<EOF

恢复步骤(参考):
  # 恢复到指定库(需先建库):
  createdb -h $POSTGRES_HOST -U $POSTGRES_USER hify_restore
  pg_restore -h $POSTGRES_HOST -U $POSTGRES_USER -d hify_restore -1 "$FILE"
EOF
