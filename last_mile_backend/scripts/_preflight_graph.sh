# shellcheck shell=bash
# OSM 시드로 navigation 그래프(nodes/edges)가 채워진 뒤에만
# CCTV·보안등·경사 등 "간선 속성 보강" 스크립트를 돌리도록 합니다.
#
# 사용: DATABASE_URL 설정 후
#   source "$(dirname "$0")/_preflight_graph.sh"
#   require_graph_or_exit

require_graph_or_exit() {
	if [[ -z "${DATABASE_URL:-}" ]]; then
		echo "DATABASE_URL이 설정되어 있지 않습니다." >&2
		exit 1
	fi
	local n e
	n="$(psql "$DATABASE_URL" -tAc "SELECT COUNT(*)::bigint FROM nodes WHERE is_active = true" 2>/dev/null | tr -d '[:space:]')" || n="0"
	e="$(psql "$DATABASE_URL" -tAc "SELECT COUNT(*)::bigint FROM edges WHERE is_active = true" 2>/dev/null | tr -d '[:space:]')" || e="0"
	if [[ -z "$n" || -z "$e" ]]; then
		n=0
		e=0
	fi
	if [[ "$n" -eq 0 || "$e" -eq 0 ]]; then
		echo "오류: 활성 nodes 또는 edges가 없습니다 (nodes=$n, edges=$e)." >&2
		echo "      먼저 OSM 시드를 실행하세요:  go run ./cmd/seed/   또는  docker compose --profile manual run --rm seed" >&2
		exit 1
	fi
}

# 활성 엣지의 양 끝 노드가 모두 존재하는지 확인 (노드 없이 엣지만 있으면 경로/조인이 깨짐)
require_edges_endpoints_or_exit() {
	if [[ -z "${DATABASE_URL:-}" ]]; then
		echo "DATABASE_URL이 설정되어 있지 않습니다." >&2
		exit 1
	fi
	local orphans
	orphans="$(psql "$DATABASE_URL" -tAc "
		SELECT COUNT(*)::bigint FROM edges e
		WHERE e.is_active = true
		  AND (
		    NOT EXISTS (SELECT 1 FROM nodes n WHERE n.id = e.from_node_id AND n.is_active = true)
		    OR NOT EXISTS (SELECT 1 FROM nodes n WHERE n.id = e.to_node_id AND n.is_active = true)
		  );
	" 2>/dev/null | tr -d '[:space:]')" || orphans="0"
	if [[ -z "$orphans" ]]; then
		orphans=0
	fi
	if [[ "$orphans" != "0" ]]; then
		echo "오류: 끝 노드가 없는 엣지(고아 엣지)가 ${orphans}건 있습니다." >&2
		echo "      그래프는 반드시 nodes 적재 후 edges 적재 순서로 시드하세요 (cmd/seed)." >&2
		exit 1
	fi
}
