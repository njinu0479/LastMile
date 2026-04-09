#!/usr/bin/env bash
# 송파 CCTV·조명 임포트 + 간선 밀도 SQL + 경사 샘플 → slope_grade
# 사용: DATABASE_URL=... bash scripts/run_songpa_import_and_slope.sh
# 로그: LOG_FILE 환경 변수로 지정 (기본: /tmp/lastmile_songpa_slope.log)

set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
: "${DATABASE_URL:?DATABASE_URL 필요}"
LOG_FILE="${LOG_FILE:-/tmp/lastmile_songpa_slope.log}"
export CMDPROGRESS_LINES=1
exec > >(tee -a "$LOG_FILE") 2>&1
echo "======== 시작 $(date -Iseconds) ========"
echo "로그: $LOG_FILE"
bash "$ROOT/scripts/import_songpa_safety.sh"
echo "======== 경사 import_slope_json ========"
go run ./cmd/import_slope_json -f "$ROOT/scripts/slope_latlng_samples.json"
echo "======== 완료 $(date -Iseconds) ========"
