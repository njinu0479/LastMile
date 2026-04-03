#!/usr/bin/env bash
# Last Mile — docker-compose 의 db 서비스에 DDL 적용
# (볼륨이 예전에 만들어져 initdb.d 가 한 번도 안 돌았거나, 운영 DB에 수동 반영할 때)
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
docker compose exec -T db psql -U postgres -d lastmile -v ON_ERROR_STOP=1 \
  -f /docker-entrypoint-initdb.d/01_schema.sql
echo "OK: init_lastmile_schema.sql applied to database lastmile."
