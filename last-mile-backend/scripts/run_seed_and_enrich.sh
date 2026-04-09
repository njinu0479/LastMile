#!/usr/bin/env bash
# 전체 파이프라인 (순서 고정 — 경로 꼬임 방지):
#   [1] OSM 원본 → DB: nodes 먼저 INSERT, 그다음 edges INSERT (cmd/seed)
#   [2] scripts 원본 → 기존 간선 속성만 갱신 (CCTV·보안등 밀도, 경사 slope_grade)
#
# 계단·경사로(OSM): highway=steps 는 has_stair; ramp=yes 또는 wheelchair=yes/designated 이면
#   휠 경로용으로 계단 패널티 없음. 경사 각도는 [2]에서 slope_latlng_samples.json → slope_grade.
#
# last-mile-backend 디렉터리에서 실행:
#   export DATABASE_URL='postgres://postgres:postgres@localhost:5433/lastmile?sslmode=disable'
#   ./scripts/run_seed_and_enrich.sh
#
# Docker Compose DB만 쓸 때(동일 순서):
#   docker compose --profile manual run --rm seed
#   → Dockerfile.seed + scripts/docker_seed_pipeline.sh
#
# 그래프만 이미 있을 때 속성만 다시 넣기:
#   ./scripts/enrich_edges_from_scripts.sh
#
# 환경 변수:
#   OSM_FILE          시드용 OSM JSON (기본: raw/osm/seoul_all.json)
#   SKIP_SONGPA=1, SKIP_SLOPE=1, SLOPE_JSON (기본 slope_latlng_samples.json), CCTV_CSV, LIGHTS_CSV

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

if [[ -z "${DATABASE_URL:-}" ]]; then
  echo "DATABASE_URL을 설정하세요." >&2
  exit 1
fi

OSM_FILE="${OSM_FILE:-raw/osm/seoul_all.json}"
if [[ "${OSM_FILE}" != /* ]]; then
  OSM_FILE="${ROOT_DIR}/${OSM_FILE}"
fi

if [[ ! -f "$OSM_FILE" ]]; then
  echo "OSM 파일 없음: $OSM_FILE" >&2
  exit 1
fi

echo "======== [1/2] OSM → 그래프 (노드 먼저, 다음 엣지): $OSM_FILE ========"
OSM_FILE="$OSM_FILE" go run ./cmd/seed/

echo "======== [2/2] scripts → 간선 속성 (노드/엣지 구조는 변경 안 함) ========"
"$ROOT_DIR/scripts/enrich_edges_from_scripts.sh"

echo "[ok] run_seed_and_enrich 완료"
