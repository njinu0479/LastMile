#!/usr/bin/env bash
# OSM 시드로 생긴 그래프(nodes → edges) 위에, scripts 폴더 원본만 반영합니다.
#
# 반영 내용:
#   - 송파구 CCTV / 보안등(가로등) CSV → cctv_points, security_lights → edges.cctv_density, light_density
#   - slope_latlng_samples.json → slope_samples → edges.slope_grade
#
# 계단·경사로(has_stair): OSM 시드에서 반영(steps + ramp/wheelchair 태그 반영).
#   지형 경사(도)는 경사 샘플 → slope_grade. (원본 GeoJSON은 convert_slope_geojson_to_samples.py)
#
# 실행 (last_mile_backend 기준, 그래프가 이미 있어야 함):
#   export DATABASE_URL='postgres://...'
#   ./scripts/enrich_edges_from_scripts.sh
#
# 환경 변수:
#   SKIP_SONGPA=1   CCTV·보안등 단계 생략
#   SKIP_SLOPE=1    경사 단계 생략
#   SLOPE_JSON      기본 scripts/slope_latlng_samples.json (GeoJSON은 raw/slope/slope.json → 변환 필요)
#   CCTV_CSV, LIGHTS_CSV — import_songpa_safety.sh 와 동일

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

# shellcheck source=/dev/null
source "$ROOT_DIR/scripts/_preflight_graph.sh"
require_graph_or_exit
require_edges_endpoints_or_exit

if [[ "${SKIP_SONGPA:-}" == "1" ]]; then
	echo "======== [1/2] 송파 CCTV·보안등: SKIP ========"
else
	echo "======== [1/2] 송파 CCTV·보안등 → 간선 밀도 ========"
	"$ROOT_DIR/scripts/import_songpa_safety.sh"
fi

if [[ "${SKIP_SLOPE:-}" == "1" ]]; then
	echo "======== [2/2] 경사 slope.json: SKIP ========"
else
	SLOPE_JSON="${SLOPE_JSON:-$ROOT_DIR/scripts/slope_latlng_samples.json}"
	if [[ ! -f "$SLOPE_JSON" ]]; then
		echo "======== [2/2] 경사: 파일 없음 → SKIP ($SLOPE_JSON) ========"
		echo "        GeoJSON slope.json 만 있다면: scripts/.venv_slope/bin/python scripts/convert_slope_geojson_to_samples.py -i raw/slope/slope.json -o scripts/slope_latlng_samples.json" >&2
	else
		echo "======== [2/2] 경사 샘플 → edges.slope_grade ($SLOPE_JSON) ========"
		go run ./cmd/import_slope_json -f "$SLOPE_JSON"
	fi
fi

echo "[ok] enrich_edges_from_scripts 완료 (노드/간선 구조는 시드만 변경, 여기서는 간선 속성만 갱신)"
echo "    psql 없이 동일 갱신만 다시: go run ./cmd/enrich_edges"
