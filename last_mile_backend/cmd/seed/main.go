// cmd/seed/main.go
// Last Mile 프로젝트 — OSM 데이터 시딩 (2단계 방식)
//
// 핵심 전략 (원본 OSM 반영 순서):
//   1단계: 교차로 기준으로 필요한 노드 ID·좌표만 수집 → DB(nodes)에 먼저 전부 반영
//   2단계: 동일 OSM을 다시 스캔해 엣지만 수집 → 노드가 DB에 있음을 전제로 edges 반영 (FK 안전)
//
// 실행:
//   OSM_FILE="raw/osm/seoul_all.json" go run ./cmd/seed/

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

// ─────────────────────────────────────────
// 상수
// ─────────────────────────────────────────

const (
	batchSize      = 500
	defaultOSMFile = "raw/osm/seoul_all.json"
)

var walkable = map[string]bool{
	"footway":       true,
	"pedestrian":    true,
	"path":          true,
	"steps":         true,
	"residential":   true,
	"living_street": true,
	"service":       true,
	"primary":       true,
	"secondary":     true,
	"tertiary":      true,
	"unclassified":  true,
}

var mainRoad = map[string]bool{
	"primary":   true,
	"secondary": true,
	"tertiary":  true,
}

// ─────────────────────────────────────────
// OSM 구조체
// ─────────────────────────────────────────

type osmData struct {
	Elements []osmElement `json:"elements"`
}

type osmElement struct {
	Type string            `json:"type"`
	ID   int64             `json:"id"`
	Lat  float64           `json:"lat"`
	Lon  float64           `json:"lon"`
	Tags map[string]string `json:"tags"`
	Refs []int64           `json:"nodes"`
}

// ─────────────────────────────────────────
// DB Row 구조체
// ─────────────────────────────────────────

type nodeRow struct {
	id       string
	lat      float64
	lng      float64
	nodeType string
}

type edgeRow struct {
	id         string
	fromID     string
	toID       string
	distanceM  float64
	hasStair   bool
	isMainRoad bool
	light      float64
	cctv       float64
}

// ─────────────────────────────────────────
// main
// ─────────────────────────────────────────

func main() {
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/last_mile?sslmode=disable"
	}

	osmFile := os.Getenv("OSM_FILE")
	if osmFile == "" {
		osmFile = defaultOSMFile
	}
	log.Printf("[seed] OSM 파일: %s", osmFile)

	db, err := sqlx.Connect("postgres", dbURL)
	if err != nil {
		log.Fatalf("[seed] DB 연결 실패: %v", err)
	}
	defer db.Close()
	log.Println("[seed] DB 연결 성공")

	ctx := context.Background()

	// ── 1. JSON 로드 ──────────────────────────────────────────
	raw, err := os.ReadFile(osmFile)
	if err != nil {
		log.Fatalf("[seed] OSM 파일 읽기 실패: %v", err)
	}
	log.Printf("[seed] OSM 파일 읽기 완료 (%.1f MB)", float64(len(raw))/1024/1024)

	var osm osmData
	if err := json.Unmarshal(raw, &osm); err != nil {
		log.Fatalf("[seed] JSON 파싱 실패: %v", err)
	}
	log.Printf("[seed] 총 element 수: %d", len(osm.Elements))

	// ── 2. 노드 좌표 맵 구성 ──────────────────────────────────
	type latLng struct{ lat, lng float64 }
	nodeMap := make(map[int64]latLng, len(osm.Elements))
	for _, el := range osm.Elements {
		if el.Type == "node" {
			nodeMap[el.ID] = latLng{el.Lat, el.Lon}
		}
	}
	log.Printf("[seed] 전체 노드 수: %d", len(nodeMap))

	// ── 3. 교차로 노드 탐지 ───────────────────────────────────
	nodeRefCount := make(map[int64]int, len(nodeMap))
	for _, el := range osm.Elements {
		if el.Type != "way" {
			continue
		}
		hw := strings.ToLower(el.Tags["highway"])
		if !walkable[hw] || len(el.Refs) < 2 {
			continue
		}
		nodeRefCount[el.Refs[0]] += 2
		nodeRefCount[el.Refs[len(el.Refs)-1]] += 2
		for _, ref := range el.Refs[1 : len(el.Refs)-1] {
			nodeRefCount[ref]++
		}
	}

	intersections := make(map[int64]bool)
	for nodeID, count := range nodeRefCount {
		if count >= 2 {
			intersections[nodeID] = true
		}
	}
	log.Printf("[seed] 교차로 노드 수: %d (전체의 %.1f%%)",
		len(intersections),
		float64(len(intersections))/float64(len(nodeMap))*100,
	)

	// ── 4. 1차 스캔: 노드만 수집 (엣지는 아직 메모리에 쌓지 않음) ───────────
	seenNodes := make(map[int64]bool)
	var allNodes []nodeRow
	wayCount := 0

	for _, el := range osm.Elements {
		if el.Type != "way" {
			continue
		}
		hw := strings.ToLower(el.Tags["highway"])
		if !walkable[hw] || len(el.Refs) < 2 {
			continue
		}
		wayCount++

		prevIntersection := el.Refs[0]
		accDist := 0.0

		for i := 1; i < len(el.Refs); i++ {
			curRef := el.Refs[i]
			prevRef := el.Refs[i-1]

			prevCoord, ok1 := nodeMap[prevRef]
			curCoord, ok2 := nodeMap[curRef]
			if ok1 && ok2 {
				accDist += haversineM(prevCoord.lat, prevCoord.lng, curCoord.lat, curCoord.lng)
			}

			if intersections[curRef] {
				fromID := fmt.Sprintf("%d", prevIntersection)
				toID := fmt.Sprintf("%d", curRef)

				if !seenNodes[prevIntersection] {
					seenNodes[prevIntersection] = true
					if coord, ok := nodeMap[prevIntersection]; ok {
						allNodes = append(allNodes, nodeRow{
							id: fromID, lat: coord.lat, lng: coord.lng, nodeType: "street",
						})
					}
				}
				if !seenNodes[curRef] {
					seenNodes[curRef] = true
					if coord, ok := nodeMap[curRef]; ok {
						allNodes = append(allNodes, nodeRow{
							id: toID, lat: coord.lat, lng: coord.lng, nodeType: "street",
						})
					}
				}

				prevIntersection = curRef
				accDist = 0.0
			}
		}
	}

	log.Printf("[seed] 1차 스캔 완료 — 노드: %d개, way: %d개", len(allNodes), wayCount)

	// ── 5. 노드를 DB에 먼저 전부 반영 ─────────────────────────────
	log.Printf("[seed] 노드 INSERT 시작...")
	totalNodes := 0
	for i := 0; i < len(allNodes); i += batchSize {
		end := i + batchSize
		if end > len(allNodes) {
			end = len(allNodes)
		}
		batch := allNodes[i:end]
		if err := flushNodes(ctx, db, batch); err != nil {
			log.Fatalf("[seed] nodes flush 실패: %v", err)
		}
		totalNodes += len(batch)
		if totalNodes%10000 == 0 || end == len(allNodes) {
			log.Printf("[seed] nodes 누적: %d / %d", totalNodes, len(allNodes))
		}
	}
	log.Printf("[seed] ✅ 노드 INSERT 완료: %d개", totalNodes)

	// ── 6. 2차 스캔: 엣지만 수집 (노드는 이미 DB에 존재) ─────────────────
	seenEdges := make(map[string]bool)
	var allEdges []edgeRow

	for _, el := range osm.Elements {
		if el.Type != "way" {
			continue
		}
		hw := strings.ToLower(el.Tags["highway"])
		if !walkable[hw] || len(el.Refs) < 2 {
			continue
		}

		isStair := stairEdgePenalty(hw, el.Tags)
		isMain := mainRoad[hw]
		baseLight := 0.35
		if isMain {
			baseLight = 0.75
		}
		if strings.EqualFold(el.Tags["lit"], "yes") {
			baseLight = 0.9
		}
		baseCCTV := 0.25
		if isMain {
			baseCCTV = 0.65
		}

		prevIntersection := el.Refs[0]
		accDist := 0.0

		for i := 1; i < len(el.Refs); i++ {
			curRef := el.Refs[i]
			prevRef := el.Refs[i-1]

			prevCoord, ok1 := nodeMap[prevRef]
			curCoord, ok2 := nodeMap[curRef]
			if ok1 && ok2 {
				accDist += haversineM(prevCoord.lat, prevCoord.lng, curCoord.lat, curCoord.lng)
			}

			if intersections[curRef] {
				fromID := fmt.Sprintf("%d", prevIntersection)
				toID := fmt.Sprintf("%d", curRef)

				if accDist >= 1.0 {
					edgeID := fmt.Sprintf("e_%d_%d_%d", el.ID, prevIntersection, curRef)
					if !seenEdges[edgeID] {
						seenEdges[edgeID] = true
						allEdges = append(allEdges, edgeRow{
							id: edgeID, fromID: fromID, toID: toID,
							distanceM: accDist, hasStair: isStair, isMainRoad: isMain,
							light: baseLight, cctv: baseCCTV,
						})
						reverseID := fmt.Sprintf("e_%d_%d_%d_rev", el.ID, curRef, prevIntersection)
						if !seenEdges[reverseID] {
							seenEdges[reverseID] = true
							allEdges = append(allEdges, edgeRow{
								id: reverseID, fromID: toID, toID: fromID,
								distanceM: accDist, hasStair: isStair, isMainRoad: isMain,
								light: baseLight, cctv: baseCCTV,
							})
						}
					}
				}

				prevIntersection = curRef
				accDist = 0.0
			}
		}
	}

	log.Printf("[seed] 2차 스캔 완료 — 엣지: %d개", len(allEdges))

	// ── 7. 엣지 INSERT (노드가 DB에 반영된 뒤) ─────────────────
	log.Printf("[seed] 엣지 INSERT 시작...")
	totalEdges := 0
	totalSkipped := 0
	for i := 0; i < len(allEdges); i += batchSize {
		end := i + batchSize
		if end > len(allEdges) {
			end = len(allEdges)
		}
		batch := allEdges[i:end]
		skipped, err := flushEdges(ctx, db, batch)
		if err != nil {
			log.Fatalf("[seed] edges flush 실패 (노드 없이 엣지가 들어가면 경로가 깨집니다): %v", err)
		}
		totalEdges += len(batch) - skipped
		totalSkipped += skipped
		if (i/batchSize)%20 == 0 || end == len(allEdges) {
			log.Printf("[seed] edges 누적: %d / %d (스킵: %d)",
				totalEdges, len(allEdges), totalSkipped)
		}
	}
	log.Printf("[seed] ✅ 엣지 INSERT 완료: %d개 (스킵: %d개)", totalEdges, totalSkipped)

	log.Printf("[seed] ✅ 완료 — DB 반영 순서: nodes → edges | nodes: %d, edges: %d, way: %d",
		totalNodes, totalEdges, wayCount)
}

// stairEdgePenalty: OSM highway=steps 이지만 ramp=yes 또는 휠체어 통행 가능이면
// 경로 엔진의 계단 회피(has_stair)에 잡히지 않도록 false.
func stairEdgePenalty(hw string, tags map[string]string) bool {
	if hw != "steps" {
		return false
	}
	r := strings.ToLower(strings.TrimSpace(tags["ramp"]))
	if r == "yes" {
		return false
	}
	w := strings.ToLower(strings.TrimSpace(tags["wheelchair"]))
	if w == "yes" || w == "designated" {
		return false
	}
	return true
}

// ─────────────────────────────────────────
// flushNodes
// ─────────────────────────────────────────

func flushNodes(ctx context.Context, db *sqlx.DB, rows []nodeRow) error {
	const q = `
		INSERT INTO nodes (id, lat, lng, type, is_active)
		VALUES ($1, $2, $3, $4, true)
		ON CONFLICT (id) DO NOTHING`

	for _, r := range rows {
		if _, err := db.ExecContext(ctx, q, r.id, r.lat, r.lng, r.nodeType); err != nil {
			return fmt.Errorf("node %s 삽입 실패: %w", r.id, err)
		}
	}
	return nil
}

// ─────────────────────────────────────────
// flushEdges
// ─────────────────────────────────────────

func flushEdges(ctx context.Context, db *sqlx.DB, rows []edgeRow) (skipped int, err error) {
	const q = `
		INSERT INTO edges (
			id, from_node_id, to_node_id,
			distance_meters, has_stair, slope_grade,
			light_density, cctv_density,
			is_main_road, is_in_park, is_active
		) VALUES ($1,$2,$3,$4,$5,0.0,$6,$7,$8,false,true)
		ON CONFLICT (id) DO NOTHING`

	for _, r := range rows {
		if _, e := db.ExecContext(ctx, q,
			r.id, r.fromID, r.toID,
			r.distanceM, r.hasStair,
			r.light, r.cctv,
			r.isMainRoad,
		); e != nil {
			return skipped, fmt.Errorf("edge %s (%s→%s): %w", r.id, r.fromID, r.toID, e)
		}
	}
	return skipped, nil
}

// ─────────────────────────────────────────
// haversineM
// ─────────────────────────────────────────

func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6_371_000.0
	φ1 := lat1 * math.Pi / 180
	φ2 := lat2 * math.Pi / 180
	Δφ := (lat2 - lat1) * math.Pi / 180
	Δλ := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(Δφ/2)*math.Sin(Δφ/2) +
		math.Cos(φ1)*math.Cos(φ2)*math.Sin(Δλ/2)*math.Sin(Δλ/2)
	return R * 2 * math.Asin(math.Sqrt(a))
}
