// spatial/repository.go
// Last Mile 프로젝트 — Spatial 도메인 데이터 접근 레이어
//
// 역할:
//   - navigation.SpatialRepository 인터페이스를 PostGIS + sqlx로 구현
//   - BBox 기반 노드/엣지 조회 → navigation.Graph 변환
//   - KNN 쿼리로 최근접 노드 탐색
//
// 보안:
//   - 모든 쿼리는 $N 바인딩 변수 사용 (SQL Injection 원천 차단)
//   - 사용자 입력값이 쿼리 문자열에 직접 삽입되는 경우 없음

package spatial

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq" // PostgreSQL 드라이버 (side-effect import)

	"last_mile_backend/navigation"
)

// ============================================================
// 1. 상수 및 설정
// ============================================================

const (
	// KNN 탐색 반경: 출발/도착 좌표 주변 이 반경 내에서 가장 가까운 노드를 찾음
	// 단위: 미터 (ST_DWithin은 SRID 4326 기준 도(degree) 단위이므로 변환 필요)
	defaultSearchRadiusMeters = 2000.0

	// 도(degree) → 미터 변환 근사값 (위도 1도 ≈ 111,320m)
	metersPerDegree = 111_320.0

	// DB 쿼리 타임아웃
	queryTimeout = 30 * time.Second

	defaultGraphMaxNodes = 500_000
	defaultGraphMaxEdges = 1_000_000
)

// ============================================================
// 2. PostgresRepository 구조체 및 생성자
// ============================================================

// PostgresRepository : navigation.SpatialRepository 인터페이스 구현체
// sqlx.DB를 래핑하여 PostGIS 공간 쿼리를 실행
type PostgresRepository struct {
	db       *sqlx.DB
	maxNodes int
	maxEdges int
}

// NewPostgresRepository : DB 커넥션 풀을 주입받아 Repository 생성
//
// 호출 예시 (main.go 또는 db/connect.go):
//
//	db, err := sqlx.Connect("postgres", dsn)
//	repo := spatial.NewPostgresRepository(db)
//	navService := navigation.NewNavigationService(repo)
func NewPostgresRepository(db *sqlx.DB) *PostgresRepository {
	return &PostgresRepository{
		db:       db,
		maxNodes: envPositiveInt("GRAPH_CONTEXT_MAX_NODES", defaultGraphMaxNodes),
		maxEdges: envPositiveInt("GRAPH_CONTEXT_MAX_EDGES", defaultGraphMaxEdges),
	}
}

func envPositiveInt(key string, def int) int {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return def
	}
	return v
}

// ============================================================
// 2-1. 게이트웨이 승인 → 그래프 반영
// ============================================================

// ApplyGatewayGraph : approved gateway를 nodes/edges 테이블에 반영(또는 비활성화)한다.
//
// 단순 정책:
// - gateway.properties.path_coords(2점 이상)가 있으면:
//   - 시작/끝에 gateway 노드 2개(gw_<uuid>_a, gw_<uuid>_b) 생성
//   - 각 끝점을 최근접 도로 노드에 link edge로 연결
//   - 두 gateway 노드를 shortcut edge로 연결(거리=polyline 길이 합)
// - path_coords가 없으면:
//   - 대표점에 gateway 노드 1개(gw_<uuid>_p) + 최근접 도로 노드에 link edge
func (r *PostgresRepository) ApplyGatewayGraph(ctx context.Context, gw *Gateway, active bool) error {
	if gw == nil || strings.TrimSpace(gw.ID) == "" {
		return errors.New("gateway가 비어있습니다")
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("tx 시작 실패: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	prefix := fmt.Sprintf("gw_%s", gw.ID)

	if !active {
		// soft delete: 노드/엣지 비활성화
		if _, err = tx.ExecContext(ctx, `UPDATE edges SET is_active = FALSE WHERE id LIKE $1`, prefix+"%"); err != nil {
			return fmt.Errorf("edges 비활성화 실패: %w", err)
		}
		if _, err = tx.ExecContext(ctx, `UPDATE nodes SET is_active = FALSE WHERE id LIKE $1`, prefix+"%"); err != nil {
			return fmt.Errorf("nodes 비활성화 실패: %w", err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("tx 커밋 실패: %w", err)
		}
		return nil
	}

	// parse path_coords
	type coord struct{ Lat, Lng float64 }
	var coords []coord
	if gw.Properties != nil {
		if raw, ok := gw.Properties["path_coords"]; ok {
			if arr, ok := raw.([]interface{}); ok {
				for _, it := range arr {
					m, ok := it.(map[string]interface{})
					if !ok {
						continue
					}
					latV, latOK := m["lat"].(float64)
					lngV, lngOK := m["lng"].(float64)
					if latOK && lngOK {
						coords = append(coords, coord{Lat: latV, Lng: lngV})
					}
				}
			}
		}
	}
	if len(coords) == 0 {
		coords = append(coords, coord{Lat: gw.Lat, Lng: gw.Lng})
	}

	upsertNode := func(id string, lat, lng float64) error {
		_, e := tx.ExecContext(ctx, `
			INSERT INTO nodes (id, lat, lng, type, is_active)
			VALUES ($1, $2, $3, 'gateway', TRUE)
			ON CONFLICT (id) DO UPDATE
			  SET lat = EXCLUDED.lat, lng = EXCLUDED.lng, type = 'gateway', is_active = TRUE
		`, id, lat, lng)
		return e
	}

	upsertEdge := func(id, fromID, toID string, dist float64) error {
		_, e := tx.ExecContext(ctx, `
			INSERT INTO edges (
				id, from_node_id, to_node_id, distance_meters,
				has_stair, slope_grade, light_density, cctv_density, is_main_road, is_in_park, is_active
			) VALUES (
				$1, $2, $3, $4,
				FALSE, 0.0, 0.5, 0.5, FALSE, FALSE, TRUE
			)
			ON CONFLICT (id) DO UPDATE
			  SET from_node_id = EXCLUDED.from_node_id,
			      to_node_id = EXCLUDED.to_node_id,
			      distance_meters = EXCLUDED.distance_meters,
			      is_active = TRUE
		`, id, fromID, toID, dist)
		return e
	}

	haversine := func(aLat, aLng, bLat, bLng float64) float64 {
		const R = 6_371_000.0
		dLat := (bLat - aLat) * math.Pi / 180.0
		dLng := (bLng - aLng) * math.Pi / 180.0
		lat1 := aLat * math.Pi / 180.0
		lat2 := bLat * math.Pi / 180.0
		sinDLat := math.Sin(dLat / 2)
		sinDLng := math.Sin(dLng / 2)
		h := sinDLat*sinDLat + math.Cos(lat1)*math.Cos(lat2)*sinDLng*sinDLng
		return 2 * R * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
	}

	nearestNode := func(lat, lng float64) (string, float64, float64, error) {
		id, e := r.FindNearestNodeID(ctx, lat, lng, nil)
		if e != nil {
			return "", 0, 0, e
		}
		var nLat, nLng float64
		if e2 := tx.QueryRowxContext(ctx, `SELECT lat, lng FROM nodes WHERE id = $1 AND is_active=TRUE`, id).Scan(&nLat, &nLng); e2 != nil {
			return "", 0, 0, e2
		}
		return id, nLat, nLng, nil
	}

	if len(coords) == 1 {
		p := coords[0]
		gwNodeID := prefix + "_p"
		if err = upsertNode(gwNodeID, p.Lat, p.Lng); err != nil {
			return fmt.Errorf("gateway node upsert 실패: %w", err)
		}
		nearID, nLat, nLng, e := nearestNode(p.Lat, p.Lng)
		if e != nil {
			return fmt.Errorf("최근접 노드 탐색 실패: %w", e)
		}
		if err = upsertEdge(prefix+"_link", nearID, gwNodeID, haversine(p.Lat, p.Lng, nLat, nLng)); err != nil {
			return fmt.Errorf("link edge upsert 실패: %w", err)
		}
	} else {
		a := coords[0]
		b := coords[len(coords)-1]
		aID := prefix + "_a"
		bID := prefix + "_b"
		if err = upsertNode(aID, a.Lat, a.Lng); err != nil {
			return fmt.Errorf("gateway node A upsert 실패: %w", err)
		}
		if err = upsertNode(bID, b.Lat, b.Lng); err != nil {
			return fmt.Errorf("gateway node B upsert 실패: %w", err)
		}
		nearA, aLat, aLng, e := nearestNode(a.Lat, a.Lng)
		if e != nil {
			return fmt.Errorf("최근접 노드 탐색 실패(A): %w", e)
		}
		nearB, bLat, bLng, e := nearestNode(b.Lat, b.Lng)
		if e != nil {
			return fmt.Errorf("최근접 노드 탐색 실패(B): %w", e)
		}
		if err = upsertEdge(prefix+"_link_a", nearA, aID, haversine(a.Lat, a.Lng, aLat, aLng)); err != nil {
			return fmt.Errorf("link edge upsert 실패(A): %w", err)
		}
		if err = upsertEdge(prefix+"_link_b", bID, nearB, haversine(b.Lat, b.Lng, bLat, bLng)); err != nil {
			return fmt.Errorf("link edge upsert 실패(B): %w", err)
		}
		shortcutDist := 0.0
		for i := 0; i < len(coords)-1; i++ {
			shortcutDist += haversine(coords[i].Lat, coords[i].Lng, coords[i+1].Lat, coords[i+1].Lng)
		}
		if err = upsertEdge(prefix+"_shortcut", aID, bID, shortcutDist); err != nil {
			return fmt.Errorf("shortcut edge upsert 실패: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("tx 커밋 실패: %w", err)
	}
	return nil
}

// ============================================================
// 2-2. Admin graph edit (노드/엣지 생성/삭제)
// ============================================================

func (r *PostgresRepository) CreateGraphNode(ctx context.Context, lat, lng float64, nodeType string) (*navigation.Node, error) {
	if strings.TrimSpace(nodeType) == "" {
		nodeType = "gateway"
	}
	var id string
	if err := r.db.QueryRowxContext(ctx, `SELECT 'admin_' || gen_random_uuid()::text`).Scan(&id); err != nil {
		return nil, fmt.Errorf("node id 생성 실패: %w", err)
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO nodes (id, lat, lng, type, is_active) VALUES ($1,$2,$3,$4,TRUE)`, id, lat, lng, nodeType)
	if err != nil {
		return nil, fmt.Errorf("node insert 실패: %w", err)
	}
	return &navigation.Node{ID: id, Lat: lat, Lng: lng, Type: nodeType}, nil
}

func (r *PostgresRepository) DeactivateGraphNode(ctx context.Context, nodeID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("tx 시작 실패: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, `UPDATE nodes SET is_active=FALSE WHERE id=$1`, nodeID); err != nil {
		return fmt.Errorf("node 비활성화 실패: %w", err)
	}
	// 연결된 엣지도 함께 비활성화 (dangling 방지)
	if _, err = tx.ExecContext(ctx, `UPDATE edges SET is_active=FALSE WHERE from_node_id=$1 OR to_node_id=$1`, nodeID); err != nil {
		return fmt.Errorf("connected edges 비활성화 실패: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("tx 커밋 실패: %w", err)
	}
	return nil
}

func (r *PostgresRepository) CreateGraphEdge(ctx context.Context, fromID, toID string) (*navigation.Edge, error) {
	var id string
	if err := r.db.QueryRowxContext(ctx, `SELECT 'admin_edge_' || gen_random_uuid()::text`).Scan(&id); err != nil {
		return nil, fmt.Errorf("edge id 생성 실패: %w", err)
	}
	var aLat, aLng, bLat, bLng float64
	if err := r.db.QueryRowxContext(ctx, `SELECT lat,lng FROM nodes WHERE id=$1 AND is_active=TRUE`, fromID).Scan(&aLat, &aLng); err != nil {
		return nil, fmt.Errorf("from node 조회 실패: %w", err)
	}
	if err := r.db.QueryRowxContext(ctx, `SELECT lat,lng FROM nodes WHERE id=$1 AND is_active=TRUE`, toID).Scan(&bLat, &bLng); err != nil {
		return nil, fmt.Errorf("to node 조회 실패: %w", err)
	}
	dist := func(aLat, aLng, bLat, bLng float64) float64 {
		const R = 6_371_000.0
		dLat := (bLat - aLat) * math.Pi / 180.0
		dLng := (bLng - aLng) * math.Pi / 180.0
		lat1 := aLat * math.Pi / 180.0
		lat2 := bLat * math.Pi / 180.0
		sinDLat := math.Sin(dLat / 2)
		sinDLng := math.Sin(dLng / 2)
		h := sinDLat*sinDLat + math.Cos(lat1)*math.Cos(lat2)*sinDLng*sinDLng
		return 2 * R * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
	}(aLat, aLng, bLat, bLng)

	features := navigation.EdgeFeatures{
		HasStair:     false,
		SlopeGrade:   0,
		LightDensity: 0.5,
		CCTVDensity:  0.5,
		IsMainRoad:   false,
		IsInPark:     false,
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO edges (
			id, from_node_id, to_node_id, distance_meters,
			has_stair, slope_grade, light_density, cctv_density, is_main_road, is_in_park, is_active
		) VALUES ($1,$2,$3,$4,FALSE,0.0,0.5,0.5,FALSE,FALSE,TRUE)
	`, id, fromID, toID, dist)
	if err != nil {
		return nil, fmt.Errorf("edge insert 실패: %w", err)
	}
	return &navigation.Edge{ID: id, FromID: fromID, ToID: toID, Distance: dist, Features: features}, nil
}

func (r *PostgresRepository) DeactivateGraphEdge(ctx context.Context, edgeID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE edges SET is_active=FALSE WHERE id=$1`, edgeID)
	if err != nil {
		return fmt.Errorf("edge 비활성화 실패: %w", err)
	}
	return nil
}

// ============================================================
// 3. DB 스캔용 내부 Row 구조체
//    sqlx의 StructScan을 사용하기 위해 db 태그를 정확히 지정
//    navigation 패키지 구조체와 분리하여 DB 스키마 변경 시 영향 최소화
// ============================================================

// nodeRow : nodes 테이블 스캔용 내부 구조체
type nodeRow struct {
	ID   string  `db:"id"`
	Lat  float64 `db:"lat"`
	Lng  float64 `db:"lng"`
	Type string  `db:"type"`
}

// edgeRow : edges 테이블 스캔용 내부 구조체
type edgeRow struct {
	ID             string  `db:"id"`
	FromNodeID     string  `db:"from_node_id"`
	ToNodeID       string  `db:"to_node_id"`
	DistanceMeters float64 `db:"distance_meters"`
	HasStair       bool    `db:"has_stair"`
	SlopeGrade     float64 `db:"slope_grade"`
	LightDensity   float64 `db:"light_density"`
	CCTVDensity    float64 `db:"cctv_density"`
	IsMainRoad     bool    `db:"is_main_road"`
	IsInPark       bool    `db:"is_in_park"`
}

// ============================================================
// 4. LoadGraphContext 구현
//    navigation.SpatialRepository 인터페이스의 핵심 메서드
// ============================================================

// LoadGraphContext : BBox 범위 내 노드/엣지를 PostGIS에서 조회 →
//
//	navigation.Graph 해시 테이블로 변환하여 반환
//
// SQL 보안:
//   - minLat, minLng, maxLat, maxLng 는 모두 $N 바인딩 변수로 처리
//   - ST_MakeEnvelope($1,$2,$3,$4,4326): 사용자 입력이 함수 인자로만 전달됨
//
// 성능:
//   - nodes 쿼리: GIST 인덱스(idx_nodes_geom) 활용
//   - edges 쿼리: from_node_id IN (...) 방식 대신 JOIN으로 PostGIS 인덱스 재사용
func (r *PostgresRepository) LoadGraphContext(
	ctx context.Context,
	minLat, minLng, maxLat, maxLng float64,
) (*navigation.Graph, error) {
	// 쿼리 타임아웃 컨텍스트
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	// 범위 유효성 검사 (DB 부하 방어)
	if err := validateBBox(minLat, minLng, maxLat, maxLng); err != nil {
		return nil, fmt.Errorf("BBox 유효성 검사 실패: %w", err)
	}

	g := navigation.NewGraph()

	// ── Step 1: BBox 내 활성 노드 조회 ──────────────────────────────
	if err := r.loadNodes(ctx, g, minLat, minLng, maxLat, maxLng); err != nil {
		return nil, fmt.Errorf("노드 로드 실패: %w", err)
	}

	if len(g.Nodes) == 0 {
		// 노드가 없으면 엣지 조회 불필요
		log.Printf("[spatial] BBox(%.4f,%.4f,%.4f,%.4f) 내 노드 없음",
			minLat, minLng, maxLat, maxLng)
		return g, nil
	}

	// ── Step 2: BBox 내 활성 엣지 조회 ──────────────────────────────
	if err := r.loadEdges(ctx, g, minLat, minLng, maxLat, maxLng); err != nil {
		return nil, fmt.Errorf("엣지 로드 실패: %w", err)
	}

	log.Printf("[spatial] 그래프 로드 완료 | 노드: %d개, 엣지 방향: %d개",
		len(g.Nodes), countEdges(g))

	return g, nil
}

// loadNodes : BBox 내 노드를 조회하여 Graph에 추가
func (r *PostgresRepository) loadNodes(
	ctx context.Context,
	g *navigation.Graph,
	minLat, minLng, maxLat, maxLng float64,
) error {
	// ────────────────────────────────────────────────────────────────
	// SQL: ST_MakeEnvelope(minLng, minLat, maxLng, maxLat, SRID)
	//      주의: PostGIS는 (경도, 위도) 순서 = (X, Y) 순서
	//
	// 바인딩 변수:
	//   $1 = minLng (경도 최솟값)
	//   $2 = minLat (위도 최솟값)
	//   $3 = maxLng (경도 최댓값)
	//   $4 = maxLat (위도 최댓값)
	//   $5 = maxNodes (결과 수 상한 — LIMIT)
	// ────────────────────────────────────────────────────────────────
	const query = `
		SELECT
			id,
			lat,
			lng,
			type
		FROM nodes
		WHERE
			is_active = TRUE
			AND ST_Within(
				geom,
				ST_MakeEnvelope($1, $2, $3, $4, 4326)
			)
		LIMIT $5
	`

	rows, err := r.db.QueryxContext(ctx, query,
		minLng, minLat, maxLng, maxLat, // $1~$4: PostGIS (X=lng, Y=lat)
		r.maxNodes, // $5: LIMIT
	)
	if err != nil {
		return fmt.Errorf("nodes 쿼리 실행 오류: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var row nodeRow
		if err := rows.StructScan(&row); err != nil {
			return fmt.Errorf("node 행 스캔 오류: %w", err)
		}
		navigation.AddNode(g, &navigation.Node{
			ID:   row.ID,
			Lat:  row.Lat,
			Lng:  row.Lng,
			Type: row.Type,
		})
	}

	// rows.Err(): 반복 중 발생한 네트워크/드라이버 오류 확인
	if err := rows.Err(); err != nil {
		return fmt.Errorf("nodes 결과셋 순회 오류: %w", err)
	}
	log.Printf("[repo] loadEdges 완료: AdjList 항목 수=%d", len(g.AdjList))
	return nil
}

// loadEdges : BBox 내 엣지를 조회하여 Graph에 추가
//
// 전략: FROM 노드와 TO 노드 모두 BBox 안에 있는 엣지만 포함
//
//	→ 반쪽짜리 엣지(한 끝점이 BBox 밖)로 인한 dangling edge 방지
//	→ 두 노드 테이블을 JOIN하고 각각 ST_Within 조건 적용
func (r *PostgresRepository) loadEdges(
	ctx context.Context,
	g *navigation.Graph,
	minLat, minLng, maxLat, maxLng float64,
) error {
	log.Printf("[repo] loadEdges 진입: minLng=%.4f minLat=%.4f maxLng=%.4f maxLat=%.4f",
		minLng, minLat, maxLng, maxLat)
	// ────────────────────────────────────────────────────────────────
	// SQL 설계 포인트:
	//   1. edges JOIN nodes(fn) JOIN nodes(tn): 양 끝점이 모두 BBox 안
	//   2. approved 게이트웨이만 포함 (spatial/gateways pending 제외)
	//      → 엣지 자체에 is_active 플래그로 관리
	//   3. 바인딩 변수 $1~$4: BBox 좌표 (두 번씩 사용)
	//   4. $5: LIMIT (maxEdges)
	// ────────────────────────────────────────────────────────────────
	const query = `
    SELECT
        e.id,
        e.from_node_id,
        e.to_node_id,
        e.distance_meters,
        e.has_stair,
        e.slope_grade,
        e.light_density,
        e.cctv_density,
        e.is_main_road,
        e.is_in_park
    FROM edges e
    JOIN nodes fn ON fn.id = e.from_node_id
    JOIN nodes tn ON tn.id = e.to_node_id
    WHERE
        e.is_active = TRUE
        AND ST_Within(
            fn.geom,
            ST_MakeEnvelope($1, $2, $3, $4, 4326)
        )
        AND ST_Within(
            tn.geom,
            ST_MakeEnvelope($5, $6, $7, $8, 4326)
        )
    LIMIT $9
`
	// 바인딩 변수 노트:
	// sqlx는 동일 위치 파라미터($1~$4)를 두 번 써도 args를 순서대로 바인딩함
	// → $1,$2,$3,$4 가 fn.geom과 tn.geom에 재사용됨 (PostgreSQL 표준 동작)

	rows, err := r.db.QueryxContext(ctx, query,
		minLng, minLat, maxLng, maxLat, // $1~$4: fn.geom
		minLng, minLat, maxLng, maxLat, // $5~$8: tn.geom (동일 값 재전달)
		r.maxEdges, // $9: LIMIT
	)
	if err != nil {
		return fmt.Errorf("edges 쿼리 실행 오류: %w", err)
	}
	defer rows.Close()

	skipped := 0

	loaded := 0

	for rows.Next() {
		var row edgeRow
		if err := rows.StructScan(&row); err != nil {
			return fmt.Errorf("edge 행 스캔 오류: %w", err)
		}

		// Graph에 등록된 노드의 엣지인지 이중 검증
		// (LIMIT으로 노드가 잘렸을 때 dangling edge 방어)
		if _, fromOK := g.Nodes[row.FromNodeID]; !fromOK {
			log.Printf("[repo] dangling edge 스킵 (from): %s", row.ID)
			continue
		}
		if _, toOK := g.Nodes[row.ToNodeID]; !toOK {
			log.Printf("[repo] dangling edge 스킵 (to): %s", row.ID)
			continue
		}

		navigation.AddEdge(g, &navigation.Edge{
			ID:       row.ID,
			FromID:   row.FromNodeID,
			ToID:     row.ToNodeID,
			Distance: row.DistanceMeters,
			Features: navigation.EdgeFeatures{
				HasStair:     row.HasStair,
				SlopeGrade:   row.SlopeGrade,
				LightDensity: row.LightDensity,
				CCTVDensity:  row.CCTVDensity,
				IsMainRoad:   row.IsMainRoad,
				IsInPark:     row.IsInPark,
			},
		})
		loaded++
	}
	log.Printf("[repo] loadEdges 결과: loaded=%d skipped=%d", loaded, skipped)

	if err := rows.Err(); err != nil {
		return fmt.Errorf("edges 결과셋 순회 오류: %w", err)
	}

	return nil
}

// ============================================================
// 5. FindNearestNodeID 구현
//    navigation.SpatialRepository 인터페이스 메서드
// ============================================================

// FindNearestNodeID : 주어진 좌표에서 가장 가까운 활성 노드 ID를 반환
//
// 전략: ST_DWithin(반경 필터) + ORDER BY ST_Distance(정렬) + LIMIT 1
//   - ST_DWithin: GIST 인덱스를 활용한 빠른 후보 필터링 (O(log N))
//   - ST_Distance: 필터된 후보 중에서 실제 최근접 노드 선택
//   - 두 함수를 분리함으로써 전체 테이블 정렬(Seq Scan) 방지
//
// SQL 보안:
//   - lat, lng, radiusDeg, LIMIT 모두 $N 바인딩 (동적 문자열 조합 없음)
//
// 그래프 파라미터:
//   - 현재 인터페이스 계약을 유지하되, DB 조회로 처리 (그래프는 미사용)
//   - 추후 그래프 캐싱 전략으로 확장 가능
func (r *PostgresRepository) FindNearestNodeID(
	ctx context.Context,
	lat, lng float64,
	g *navigation.Graph,
) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 좌표 유효성 검사
	if err := validateCoordinate(lat, lng); err != nil {
		return "", fmt.Errorf("좌표 유효성 검사 실패: %w", err)
	}

	// 탐색 반경: 미터 → 도(degree) 변환
	// ST_DWithin은 SRID 4326(도 단위)이므로 변환 필요
	radiusDeg := defaultSearchRadiusMeters / metersPerDegree

	// ────────────────────────────────────────────────────────────────
	// SQL 설계:
	//
	//   ST_SetSRID(ST_MakePoint($1, $2), 4326)
	//     → $1=lng(경도), $2=lat(위도) — PostGIS Point는 (X=lng, Y=lat)
	//
	//   ST_DWithin(geom, target, $3)
	//     → $3=radiusDeg: GIST 인덱스 기반 반경 필터 (빠름)
	//
	//   ORDER BY ST_Distance(geom, target)
	//     → DWithin 통과 후보 중 실제 최근접 정렬
	//
	//   LIMIT 1
	//     → 첫 번째 결과 = 최근접 노드
	// ────────────────────────────────────────────────────────────────
	const query = `
    WITH nearby AS (
        SELECT n.id,
               ST_Distance(n.geom, ST_SetSRID(ST_MakePoint($1, $2), 4326)) as dist,
               (SELECT COUNT(*) FROM edges e 
                WHERE e.from_node_id = n.id OR e.to_node_id = n.id) as edge_cnt
        FROM nodes n
        WHERE
            n.is_active = TRUE
            AND ST_DWithin(
                n.geom,
                ST_SetSRID(ST_MakePoint($1, $2), 4326),
                $3
            )
    )
    SELECT id FROM nearby
    WHERE edge_cnt >= 3
    ORDER BY dist
    LIMIT 1
`
	// 바인딩:
	//   $1 = lng  (경도 — PostGIS X축)
	//   $2 = lat  (위도 — PostGIS Y축)
	//   $3 = radiusDeg (탐색 반경, 도 단위)

	var nodeID string
	err := r.db.QueryRowxContext(ctx, query, lng, lat, radiusDeg).Scan(&nodeID)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		// 반경 내 노드 없음 → 반경 2배로 재시도
		return r.findNearestWithExpandedRadius(ctx, lat, lng, radiusDeg*2)
	case err != nil:
		return "", fmt.Errorf("최근접 노드 쿼리 오류: %w", err)
	}

	return nodeID, nil
}

// findNearestWithExpandedRadius : 초기 반경 내 노드가 없을 때 반경 확장 후 재시도
// 재귀 없이 단순 1회 확장으로 제한 (무한 재귀 방지)
func (r *PostgresRepository) findNearestWithExpandedRadius(
	ctx context.Context,
	lat, lng, expandedRadiusDeg float64,
) (string, error) {
	const query = `
		SELECT id
		FROM nodes
		WHERE
			is_active = TRUE
			AND ST_DWithin(
				geom,
				ST_SetSRID(ST_MakePoint($1, $2), 4326),
				$3
			)
		ORDER BY
			ST_Distance(
				geom,
				ST_SetSRID(ST_MakePoint($1, $2), 4326)
			)
		LIMIT 1
	`

	var nodeID string
	err := r.db.QueryRowxContext(ctx, query, lng, lat, expandedRadiusDeg).Scan(&nodeID)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf(
			"반경 %.0fm 내에 활성 노드가 없습니다. 서비스 지원 지역을 확인해주세요",
			expandedRadiusDeg*metersPerDegree,
		)
	case err != nil:
		return "", fmt.Errorf("확장 반경 노드 쿼리 오류: %w", err)
	}

	log.Printf("[spatial] 반경 확장 후 노드 발견 (%.0fm 반경)",
		expandedRadiusDeg*metersPerDegree)

	return nodeID, nil
}

// ============================================================
// 6. 유효성 검사 헬퍼
// ============================================================

// validateBBox : BBox 좌표의 논리적 유효성 검사
// DB 쿼리 실행 전 잘못된 범위를 조기에 차단
func validateBBox(minLat, minLng, maxLat, maxLng float64) error {
	// 위경도 기본 범위 검사
	if minLat < -90 || maxLat > 90 {
		return errors.New("위도 범위 초과 (-90 ~ 90)")
	}
	if minLng < -180 || maxLng > 180 {
		return errors.New("경도 범위 초과 (-180 ~ 180)")
	}

	// min > max 역전 방지
	if minLat >= maxLat {
		return fmt.Errorf("minLat(%.6f)이 maxLat(%.6f)보다 크거나 같습니다", minLat, maxLat)
	}
	if minLng >= maxLng {
		return fmt.Errorf("minLng(%.6f)이 maxLng(%.6f)보다 크거나 같습니다", minLng, maxLng)
	}

	// BBox 면적 상한 (너무 넓은 범위 → 서버 과부하 방지)
	// 위도 0.5도 × 경도 0.5도 ≈ 55km × 44km 이내
	const maxSpanDeg = 2.0
	if (maxLat - minLat) > maxSpanDeg {
		return fmt.Errorf("BBox 위도 범위(%.4f°)가 허용 최대(%.1f°)를 초과합니다",
			maxLat-minLat, maxSpanDeg)
	}
	if (maxLng - minLng) > maxSpanDeg {
		return fmt.Errorf("BBox 경도 범위(%.4f°)가 허용 최대(%.1f°)를 초과합니다",
			maxLng-minLng, maxSpanDeg)
	}

	return nil
}

// validateCoordinate : 단일 좌표 유효성 검사
func validateCoordinate(lat, lng float64) error {
	if lat < -90 || lat > 90 {
		return fmt.Errorf("위도 범위 초과: %.6f (-90 ~ 90)", lat)
	}
	if lng < -180 || lng > 180 {
		return fmt.Errorf("경도 범위 초과: %.6f (-180 ~ 180)", lng)
	}
	return nil
}

// ============================================================
// 7. 디버그 헬퍼
// ============================================================

// countEdges : Graph의 총 방향성 엣지 수 카운트 (로깅용)
func countEdges(g *navigation.Graph) int {
	total := 0
	for _, edges := range g.AdjList {
		total += len(edges)
	}
	return total
}

// ============================================================
// 8. SpatialServiceRepository 인터페이스 구현 메서드 (추가)
// ============================================================

// CreateGateway : 새로운 게이트웨이를 생성하고, 생성된 객체를 반환합니다.
// (반환 타입이 *Gateway, error 여야 인터페이스 규격에 맞습니다.)
// 수정 후
func (r *PostgresRepository) CreateGateway(ctx context.Context, gw *Gateway) (*Gateway, error) {
	const query = `
		INSERT INTO gateways (lat, lng, type, status, properties, reported_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`

	propertiesJSON, err := json.Marshal(gw.Properties)
	if err != nil {
		return nil, fmt.Errorf("properties 직렬화 실패: %w", err)
	}

	err = r.db.QueryRowxContext(ctx, query,
		gw.Lat,
		gw.Lng,
		gw.Type,
		"pending",
		propertiesJSON,
		gw.ReportedBy,
	).Scan(&gw.ID, &gw.CreatedAt, &gw.UpdatedAt)

	if err != nil {
		return nil, fmt.Errorf("게이트웨이 생성 실패: %w", err)
	}
	return gw, nil
}

// CountPendingGatewaysByReporter : 사용자(제보자) 본인의 pending(대기) 제보 개수 조회
func (r *PostgresRepository) CountPendingGatewaysByReporter(ctx context.Context, reporterID string) (int, error) {
	const query = `
		SELECT COUNT(*)
		FROM gateways
		WHERE reported_by = $1
		  AND status = 'pending'
	`
	var cnt int
	if err := r.db.GetContext(ctx, &cnt, query, reporterID); err != nil {
		return 0, fmt.Errorf("pending count 조회 실패: %w", err)
	}
	return cnt, nil
}

// UpdateGatewayStatus : 게이트웨이 상태를 업데이트합니다.
// (ID, 새로운 상태, 처리 사유/비고 총 3개의 string 인자를 받습니다.)
func (r *PostgresRepository) UpdateGatewayStatus(ctx context.Context, id string, status string, reviewerID string) error {
	// remarks(비고) 필드도 함께 업데이트하도록 쿼리를 구성합니다.
	// DB 스키마에 remarks 또는 admin_note 컬럼이 있다고 가정합니다.
	const query = `
    UPDATE gateways
    SET status = $1, reviewed_by = $2, updated_at = NOW()
    WHERE id = $3
`
	result, err := r.db.ExecContext(ctx, query, status, reviewerID, id)
	if err != nil {
		return fmt.Errorf("게이트웨이 상태 업데이트 실패: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("해당 ID의 게이트웨이를 찾을 수 없습니다: %s", id)
	}

	return nil
}

// ListGatewaysByReporter : 사용자(제보자) 본인의 제보 목록 조회 (status: "", "pending", "approved", "rejected")
func (r *PostgresRepository) ListGatewaysByReporter(ctx context.Context, reporterID string, status string) ([]*Gateway, error) {
	const query = `
		SELECT
		  g.id, g.lat, g.lng, g.type, g.status, g.properties, g.reported_by, g.reviewed_by, g.created_at, g.updated_at,
		  ev.reason as decision_reason,
		  ev.created_at as decision_at
		FROM gateways g
		LEFT JOIN LATERAL (
		  SELECT reason, created_at
		  FROM gateway_events
		  WHERE gateway_id = g.id
		    AND event_type IN ('approved','rejected')
		  ORDER BY created_at DESC
		  LIMIT 1
		) ev ON TRUE
		WHERE g.reported_by = $1
		  AND ($2 = '' OR g.status = $2)
		ORDER BY g.created_at DESC
		LIMIT 200
	`

	var rows []gatewayRow
	if err := r.db.SelectContext(ctx, &rows, query, reporterID, status); err != nil {
		return nil, fmt.Errorf("내 제보 목록 조회 실패: %w", err)
	}

	out := make([]*Gateway, 0, len(rows))
	for _, row := range rows {
		gw, err := decodeGatewayRow(row)
		if err != nil {
			return nil, fmt.Errorf("내 제보 파싱 실패: %w", err)
		}
		out = append(out, gw)
	}
	return out, nil
}

// AddGatewayEvent : 게이트웨이 이벤트 로그 추가
func (r *PostgresRepository) AddGatewayEvent(ctx context.Context, gatewayID, eventType, actorID, reason string) error {
	const query = `
		INSERT INTO gateway_events (gateway_id, event_type, actor_id, reason)
		VALUES ($1::uuid, $2, NULLIF($3,'')::uuid, NULLIF($4,''))
	`
	_, err := r.db.ExecContext(ctx, query, gatewayID, eventType, actorID, reason)
	if err != nil {
		return fmt.Errorf("gateway_events insert 실패: %w", err)
	}
	return nil
}

// ListGatewayEvents : 게이트웨이 이벤트 로그 조회
func (r *PostgresRepository) ListGatewayEvents(ctx context.Context, gatewayID string) ([]*GatewayEvent, error) {
	const query = `
		SELECT id, gateway_id, event_type, COALESCE(actor_id::text,''), COALESCE(reason,''), created_at
		FROM gateway_events
		WHERE gateway_id = $1
		ORDER BY created_at ASC
	`
	rows, err := r.db.QueryxContext(ctx, query, gatewayID)
	if err != nil {
		return nil, fmt.Errorf("gateway_events 쿼리 실패: %w", err)
	}
	defer rows.Close()

	out := make([]*GatewayEvent, 0)
	for rows.Next() {
		var id, gid, etype, actor, reason string
		var created time.Time
		if err := rows.Scan(&id, &gid, &etype, &actor, &reason, &created); err != nil {
			return nil, fmt.Errorf("gateway_events 스캔 실패: %w", err)
		}
		ev := &GatewayEvent{
			ID:        id,
			GatewayID: gid,
			EventType: etype,
			ActorID:   actor,
			Reason:    reason,
			CreatedAt: created,
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gateway_events 순회 실패: %w", err)
	}

	return out, nil
}

// UpdateNodeSafetyScore : ETL 프로세스에서 계산된 안전 점수를 특정 노드에 반영합니다.
func (r *PostgresRepository) UpdateNodeSafetyScore(ctx context.Context, nodeID string, score float64) error {
	// TODO: schema.sql에 safety_score 컬럼 추가 후 활성화
	// ALTER TABLE nodes ADD COLUMN safety_score DOUBLE PRECISION DEFAULT 0.5;
	return nil
}

// GetAreaGeometry : service.go의 AreaGeometry 규격에 맞춰 데이터를 반환합니다.
func (r *PostgresRepository) GetAreaGeometry(ctx context.Context, areaID string) (*AreaGeometry, error) {
	const query = `
		SELECT id, name 
		FROM areas 
		WHERE id = $1 AND is_active = TRUE
	`

	// service.go에 정의된 구조체를 그대로 사용합니다. (새로 선언하지 마세요!)
	var area AreaGeometry

	err := r.db.QueryRowxContext(ctx, query, areaID).Scan(
		&area.AreaID,
		&area.Name,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("해당 구역을 찾을 수 없습니다: %s", areaID)
		}
		return nil, fmt.Errorf("구역 데이터 조회 실패: %w", err)
	}

	// TODO: 실제 서비스 시에는 PostGIS의 ST_AsGeoJSON 등을 사용하여
	// area.Boundary, area.Obstacles 등에 좌표 리스트를 채워 넣는 로직이 추가되어야 합니다.
	// 현재는 인터페이스 규격을 맞추기 위해 기본값(nil/empty) 상태로 반환합니다.
	area.Boundary = []Coordinate{}
	area.Obstacles = [][]Coordinate{}
	area.Gateways = []Coordinate{}

	return &area, nil
}

type gatewayRow struct {
	ID             string         `db:"id"`
	Lat            float64        `db:"lat"`
	Lng            float64        `db:"lng"`
	Type           string         `db:"type"`
	Status         string         `db:"status"`
	Properties     []byte         `db:"properties"`
	ReportedBy     sql.NullString `db:"reported_by"`
	ReviewedBy     sql.NullString `db:"reviewed_by"`
	CreatedAt      time.Time      `db:"created_at"`
	UpdatedAt      time.Time      `db:"updated_at"`
	DecisionReason sql.NullString `db:"decision_reason"`
	DecisionAt     sql.NullTime   `db:"decision_at"`
}

func decodeGatewayRow(row gatewayRow) (*Gateway, error) {
	var props map[string]interface{}
	if len(row.Properties) > 0 {
		if err := json.Unmarshal(row.Properties, &props); err != nil {
			return nil, fmt.Errorf("properties 역직렬화 실패: %w", err)
		}
	}

	gw := &Gateway{
		ID:         row.ID,
		Lat:        row.Lat,
		Lng:        row.Lng,
		Type:       row.Type,
		Status:     row.Status,
		Properties: props,
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}
	if row.ReportedBy.Valid {
		gw.ReportedBy = row.ReportedBy.String
	}
	if row.ReviewedBy.Valid {
		gw.ReviewedBy = row.ReviewedBy.String
	}
	if row.DecisionReason.Valid {
		gw.DecisionReason = row.DecisionReason.String
	}
	if row.DecisionAt.Valid {
		t := row.DecisionAt.Time
		gw.DecisionAt = &t
	}
	return gw, nil
}

// GetGatewayByID : ID를 통해 특정 게이트웨이의 상세 정보를 조회합니다.
func (r *PostgresRepository) GetGatewayByID(ctx context.Context, id string) (*Gateway, error) {
	const query = `
        SELECT id, lat, lng, type, status, properties, reported_by, reviewed_by, created_at, updated_at,
			   NULL::text as decision_reason,
			   NULL::timestamptz as decision_at
        FROM gateways
        WHERE id = $1
    `

	var row gatewayRow
	err := r.db.GetContext(ctx, &row, query, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("해당 ID의 게이트웨이를 찾을 수 없습니다: %s", id)
		}
		return nil, fmt.Errorf("게이트웨이 조회 실패: %w", err)
	}

	return decodeGatewayRow(row)
}

// ListPendingGateways : 승인 대기 중(status = 'pending')인 게이트웨이 목록을 가져옵니다.
func (r *PostgresRepository) ListPendingGateways(ctx context.Context) ([]*Gateway, error) {
	const query = `
		SELECT id, lat, lng, type, status, properties, reported_by, reviewed_by, created_at, updated_at,
			   NULL::text as decision_reason,
			   NULL::timestamptz as decision_at
		FROM gateways
		WHERE status = 'pending'
		ORDER BY created_at ASC
	`

	var rows []gatewayRow
	err := r.db.SelectContext(ctx, &rows, query)
	if err != nil {
		return nil, fmt.Errorf("대기 중인 게이트웨이 목록 조회 실패: %w", err)
	}

	out := make([]*Gateway, 0, len(rows))
	for _, row := range rows {
		gw, err := decodeGatewayRow(row)
		if err != nil {
			return nil, fmt.Errorf("대기 게이트웨이 파싱 실패: %w", err)
		}
		out = append(out, gw)
	}

	return out, nil
}

// ListGateways : 상태별/전체 제보 목록 (관리자용)
// status가 빈 문자열이면 전체, 아니면 해당 status만
func (r *PostgresRepository) ListGateways(ctx context.Context, status string) ([]*Gateway, error) {
	const query = `
		SELECT
		  g.id, g.lat, g.lng, g.type, g.status, g.properties, g.reported_by, g.reviewed_by, g.created_at, g.updated_at,
		  ev.reason as decision_reason,
		  ev.created_at as decision_at
		FROM gateways g
		LEFT JOIN LATERAL (
		  SELECT reason, created_at
		  FROM gateway_events
		  WHERE gateway_id = g.id
		    AND event_type IN ('approved','rejected')
		  ORDER BY created_at DESC
		  LIMIT 1
		) ev ON TRUE
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT 200
	`

	var rows []gatewayRow
	err := r.db.SelectContext(ctx, &rows, query, status)
	if err != nil {
		return nil, fmt.Errorf("게이트웨이 목록 조회 실패: %w", err)
	}

	out := make([]*Gateway, 0, len(rows))
	for _, row := range rows {
		gw, err := decodeGatewayRow(row)
		if err != nil {
			return nil, fmt.Errorf("게이트웨이 파싱 실패: %w", err)
		}
		out = append(out, gw)
	}
	return out, nil
}

// FetchAdminSafetyMapData : 관리자 지도용 — CCTV, security_lights, 계단 간선, 경사 간선, slope_samples 점
func (r *PostgresRepository) FetchAdminSafetyMapData(
	ctx context.Context,
	minLat, minLng, maxLat, maxLng float64,
	limit int,
) (*AdminSafetyMapResponse, error) {
	out := &AdminSafetyMapResponse{
		MinLat: minLat, MinLng: minLng, MaxLat: maxLat, MaxLng: maxLng,
		Limit:          limit,
		CCTV:           []AdminSafetyMapCCTV{},
		SecurityLights: []AdminSafetyMapLight{},
		StairEdges:     []AdminSafetyMapEdgeSegment{},
		SlopeEdges:     []AdminSafetyMapEdgeSegment{},
		SlopeSamples:   []AdminSafetyMapSlopeSample{},
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	envArgs := []interface{}{minLng, minLat, maxLng, maxLat, limit}

	const qCCTV = `
		SELECT lat, lng, purpose
		FROM cctv_points
		WHERE ST_Within(geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		LIMIT $5`
	var cctv []AdminSafetyMapCCTV
	if err := r.db.SelectContext(ctx, &cctv, qCCTV, envArgs...); err != nil {
		if !strings.Contains(err.Error(), "does not exist") {
			return nil, fmt.Errorf("cctv_points 조회 실패: %w", err)
		}
	} else {
		out.CCTV = cctv
	}

	const qLights = `
		SELECT lat, lng,
		       COALESCE(NULLIF(TRIM(install_type), ''), '조명') AS install_type,
		       COALESCE(address, '') AS address,
		       COALESCE(mgmt_org, '') AS mgmt_org
		FROM security_lights
		WHERE ST_Within(geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		LIMIT $5`
	var lights []AdminSafetyMapLight
	if err := r.db.SelectContext(ctx, &lights, qLights, envArgs...); err != nil {
		if !strings.Contains(err.Error(), "does not exist") {
			return nil, fmt.Errorf("security_lights 조회 실패: %w", err)
		}
	} else {
		out.SecurityLights = lights
	}

	const qStair = `
		SELECT e.id, fn.lat AS a_lat, fn.lng AS a_lng, tn.lat AS b_lat, tn.lng AS b_lng,
		       COALESCE(e.slope_grade, 0) AS slope_grade
		FROM edges e
		INNER JOIN nodes fn ON fn.id = e.from_node_id AND fn.is_active = TRUE
		INNER JOIN nodes tn ON tn.id = e.to_node_id AND tn.is_active = TRUE
		WHERE e.is_active = TRUE
		  AND e.has_stair = TRUE
		  AND e.id !~ '_rev$'
		  AND ST_Within(fn.geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		  AND ST_Within(tn.geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		LIMIT $5`
	var stairs []AdminSafetyMapEdgeSegment
	if err := r.db.SelectContext(ctx, &stairs, qStair, envArgs...); err != nil {
		return nil, fmt.Errorf("계단 간선 조회 실패: %w", err)
	}
	out.StairEdges = stairs

	// 경사 간선: 미리보기는 slope_grade > 0 이면 모두 표시.
	// (구버전 >= 0.02 는 scale_deg=30 기준 약 0.6° 이상만 남겨 대부분 구간이 비어 보였음)
	const qSlopeEdge = `
		SELECT e.id, fn.lat AS a_lat, fn.lng AS a_lng, tn.lat AS b_lat, tn.lng AS b_lng,
		       e.slope_grade AS slope_grade
		FROM edges e
		INNER JOIN nodes fn ON fn.id = e.from_node_id AND fn.is_active = TRUE
		INNER JOIN nodes tn ON tn.id = e.to_node_id AND tn.is_active = TRUE
		WHERE e.is_active = TRUE
		  AND COALESCE(e.slope_grade, 0) > 0
		  AND e.id !~ '_rev$'
		  AND ST_Within(fn.geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		  AND ST_Within(tn.geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		LIMIT $5`
	var slopes []AdminSafetyMapEdgeSegment
	if err := r.db.SelectContext(ctx, &slopes, qSlopeEdge, envArgs...); err != nil {
		return nil, fmt.Errorf("경사 간선 조회 실패: %w", err)
	}
	out.SlopeEdges = slopes

	const qSamples = `
		SELECT lat, lng, slope_deg
		FROM slope_samples
		WHERE ST_Within(geom, ST_MakeEnvelope($1, $2, $3, $4, 4326))
		LIMIT $5`
	var samples []AdminSafetyMapSlopeSample
	if err := r.db.SelectContext(ctx, &samples, qSamples, envArgs...); err != nil {
		if !strings.Contains(err.Error(), "does not exist") {
			return nil, fmt.Errorf("slope_samples 조회 실패: %w", err)
		}
	} else {
		out.SlopeSamples = samples
	}

	return out, nil
}
