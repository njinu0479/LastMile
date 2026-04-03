#!/usr/bin/env bash
# Docker Compose manual seed용: OSM 시드 → (선택) 송파 CCTV·조명 → (선택) 경사 샘플
# 컨테이너 안에서 실행. DATABASE_URL 필수.
#
# 환경 변수:
#   OSM_FILE          기본: <repo>/raw/osm/seoul_all.json
#   SLOPE_JSON        기본: scripts/slope_latlng_samples.json
#   SKIP_SONGPA=1     송파 CSV 단계 생략
#   SKIP_SLOPE=1      경사 단계 생략

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ -z "${DATABASE_URL:-}" ]]; then
  echo "DATABASE_URL이 비어 있습니다." >&2
  exit 1
fi

OSM_FILE="${OSM_FILE:-$ROOT_DIR/raw/osm/seoul_all.json}"
if [[ "${OSM_FILE}" != /* ]]; then
  OSM_FILE="$ROOT_DIR/$OSM_FILE"
fi
if [[ ! -f "$OSM_FILE" ]]; then
  echo "OSM 파일 없음: $OSM_FILE" >&2
  exit 1
fi

export OSM_FILE
echo "======== [1/3] OSM → nodes, edges: $OSM_FILE ========"
go run ./cmd/seed/main.go

if [[ "${SKIP_SONGPA:-}" == "1" ]]; then
  echo "======== [2/3] 송파 CCTV·조명: SKIP (SKIP_SONGPA=1) ========"
else
  SONGPA_OK=1
  RAW_SONGPA="${RAW_SONGPA:-$ROOT_DIR/raw/songpa}"
  LIGHTS="$RAW_SONGPA/songpa_lights_20211122.csv"
  CCTV=""
  for f in \
    "$RAW_SONGPA/songpa_cctv.csv" \
    "$RAW_SONGPA/songpa_cctv_combine_v2.csv" \
    "$RAW_SONGPA/songpa_cctv_combine.csv"
  do
    [[ -f "$f" ]] && CCTV="$f" && break
  done
  if [[ -z "$CCTV" ]] || [[ ! -f "$LIGHTS" ]]; then
    SONGPA_OK=0
  fi
  if [[ "$SONGPA_OK" -eq 1 ]]; then
    echo "======== [2/3] 송파 CCTV·조명 → POI + edges 밀도 갱신 ========"
    bash "$ROOT_DIR/scripts/import_songpa_safety.sh"
  else
    echo "======== [2/3] 송파 CSV 없음 — SKIP (안심 경로는 시드 기본 밀도) ========"
    echo "       CCTV: raw/songpa/songpa_cctv*.csv 중 하나, 조명: $LIGHTS" >&2
  fi
fi

if [[ "${SKIP_SLOPE:-}" == "1" ]]; then
  echo "======== [3/3] 경사 샘플: SKIP (SKIP_SLOPE=1) ========"
else
  SLOPE_FILE="${SLOPE_JSON:-$ROOT_DIR/scripts/slope_latlng_samples.json}"
  if [[ -f "$SLOPE_FILE" ]]; then
    echo "======== [3/3] 경사 샘플 → slope_grade: $SLOPE_FILE ========"
    go run ./cmd/import_slope_json -f "$SLOPE_FILE"
  else
    echo "======== [3/3] 경사 JSON 없음 — SKIP ($SLOPE_FILE) ========"
    echo "       GeoJSON만 있으면 convert_slope_geojson_to_samples.py 로 변환 후 재실행" >&2
  fi
fi

echo "[ok] docker_seed_pipeline 완료 — 경로 엔진: has_stair·slope_grade·light_density·cctv_density 반영됨"
