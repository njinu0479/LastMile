#!/usr/bin/env bash
# 송파구 CCTV / 가로등(조명) CSV → PostGIS 적재 후 edges.light_density, edges.cctv_density 갱신
#
# 사용:
#   cd last-mile-backend
#   export DATABASE_URL='postgres://...'
#   ./scripts/import_songpa_safety.sh
#
# Docker DB 예:
#   DATABASE_URL=postgres://postgres:postgres@localhost:5433/lastmile?sslmode=disable ./scripts/import_songpa_safety.sh
#
# DEDUPE_SONGPA_COORDS=1  위·경도 6자리 기준으로 좌표당 1건만 (구버전 동작)
# [4/4] 기본: go run enrich_edges -skip-slope → 5초마다 진행(경과 시간). 로그 파일은 CMDPROGRESS_LINES=1
# SONGPA_DENSITY_USE_PSQL=1 → 예전처럼 psql만 사용(진행 없음)

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

RAW_SONGPA="${RAW_SONGPA:-$ROOT_DIR/raw/songpa}"

DB_URL="${DATABASE_URL:-}"
if [[ -z "$DB_URL" ]]; then
  echo "DATABASE_URL이 비어 있습니다. last-mile-backend에서 .env를 로드하거나 export 하세요." >&2
  exit 1
fi

# shellcheck source=/dev/null
source "$ROOT_DIR/scripts/_preflight_graph.sh"
require_graph_or_exit
require_edges_endpoints_or_exit

LIGHTS_CSV="${LIGHTS_CSV:-$RAW_SONGPA/songpa_lights_20211122.csv}"
if [[ -z "${CCTV_CSV:-}" ]]; then
  for f in \
    "$RAW_SONGPA/songpa_cctv.csv" \
    "$RAW_SONGPA/songpa_cctv_combine_v2.csv" \
    "$RAW_SONGPA/songpa_cctv_combine.csv"
  do
    if [[ -f "$f" ]]; then
      CCTV_CSV="$f"
      break
    fi
  done
fi
if [[ -z "${CCTV_CSV:-}" ]] || [[ ! -f "$CCTV_CSV" ]]; then
  echo "CCTV CSV 없음. raw/songpa/songpa_cctv*.csv 중 하나를 두거나 CCTV_CSV= 경로를 지정하세요." >&2
  exit 1
fi
echo "       CCTV 원본: $CCTV_CSV"
if [[ ! -f "$LIGHTS_CSV" ]]; then
  echo "조명 CSV 없음: $LIGHTS_CSV" >&2
  exit 1
fi

DERIVED="$(mktemp -d)"
trap 'rm -rf "$DERIVED"' EXIT

echo "[1/4] CSV 정규화 (기본: 원본 행 수 유지, 공개 건수와 동일)"
CONV_ARGS=(--cctv "$CCTV_CSV" --lights "$LIGHTS_CSV" --out-dir "$DERIVED")
if [[ "${DEDUPE_SONGPA_COORDS:-}" == "1" ]]; then
  CONV_ARGS+=(--dedupe-coords)
  echo "       (DEDUPE_SONGPA_COORDS=1 → 좌표당 1건)"
fi
python3 "$ROOT_DIR/scripts/convert_songpa_safety_csvs.py" "${CONV_ARGS[@]}"

echo "[2/4] 안전 POI 테이블 생성"
psql "$DB_URL" -v ON_ERROR_STOP=1 -f "$ROOT_DIR/scripts/sql/00_create_safety_tables.sql"

echo "[3/4] 기존 POI 비우고 송파구 데이터 적재"
psql "$DB_URL" -v ON_ERROR_STOP=1 <<SQL
TRUNCATE cctv_points RESTART IDENTITY;
TRUNCATE security_lights RESTART IDENTITY;
SQL

psql "$DB_URL" -v ON_ERROR_STOP=1 -c "\\copy cctv_points(purpose,address,installed_ym,mgmt_org,lat,lng) FROM '${DERIVED}/cctv_normalized.csv' WITH (FORMAT csv, HEADER true, ENCODING 'UTF8');"
psql "$DB_URL" -v ON_ERROR_STOP=1 -c "\\copy security_lights(address,install_type,mgmt_org,lat,lng) FROM '${DERIVED}/lights_normalized.csv' WITH (FORMAT csv, HEADER true, ENCODING 'UTF8');"

echo "[4/4] 간선 밀도 갱신 (반경 내 POI 개수 → light_density / cctv_density)"
echo "      시작 $(date -Iseconds)"
# Go enrich_edges: 5초마다 경과 시간 표시 (터미널은 같은 줄 갱신, 로그는 CMDPROGRESS_LINES=1 권장)
if command -v go >/dev/null 2>&1 && [[ "${SONGPA_DENSITY_USE_PSQL:-}" != "1" ]]; then
  export DATABASE_URL="$DB_URL"
  # nohup/파일 리다이렉트 시에도 줄 단위 진행을 보려면: export CMDPROGRESS_LINES=1
  go run ./cmd/enrich_edges -skip-slope
else
  echo "      (Go 없거나 SONGPA_DENSITY_USE_PSQL=1 → psql, 완료까지 출력 없을 수 있음)"
  psql "$DB_URL" -v ON_ERROR_STOP=1 -f "$ROOT_DIR/scripts/sql/10_update_edge_safety_density.sql"
fi
echo "      종료 $(date -Iseconds)"

echo "[ok] 완료 — 안심 경로 슬라이더(safety_priority)가 반영된 균형/안심 경로에 POI 기반 밀도가 사용됩니다."
