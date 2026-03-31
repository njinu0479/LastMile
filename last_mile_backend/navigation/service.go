// navigation/service.go
// Last Mile 프로젝트 - Navigation 비즈니스 로직 레이어
// 역할: HTTP 요청을 받아 그래프를 로드하고, Engine을 호출하여 경로를 반환

package navigation

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
)

// ============================================================
// 1. SpatialRepository 인터페이스
//    spatial/repository.go에서 이 인터페이스를 구현함
//    Navigation 레이어는 구체적인 DB 구현을 전혀 알 필요가 없음 (DIP 원칙)
// ============================================================

// SpatialRepository : Spatial 도메인과의 계약 (인터페이스)
// spatial/repository.go가 구현할 메서드 목록
type SpatialRepository interface {
	// LoadGraphContext : BBox 범위 내의 노드/엣지를 DB에서 읽어 Graph 해시 테이블로 반환
	LoadGraphContext(
		ctx context.Context,
		minLat, minLng, maxLat, maxLng float64,
	) (*Graph, error)

	// FindNearestNodeID : 특정 좌표에 가장 가까운 노드 ID를 DB에서 검색
	// PostGIS의 ST_DWithin + KNN 쿼리로 구현 예정
	FindNearestNodeID(ctx context.Context, lat, lng float64, g *Graph) (string, error)
}

// ============================================================
// 2. 요청/응답 구조체 정의
// ============================================================

// Coordinate : 위경도 좌표 쌍
type Coordinate struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// RouteRequest : POST /api/v1/navigation/route 요청 바디
type RouteRequest struct {
	Origin        Coordinate  `json:"origin"`
	Destination   Coordinate  `json:"destination"`
	CustomWeights UserWeights `json:"custom_weights"`
}

// RouteDetail : 3종 경로 각각의 상세 정보
type RouteDetail struct {
	Path                []Coordinate `json:"path"`                  // 경유 좌표 목록
	TotalDistanceMeters float64      `json:"total_distance_meters"` // 실제 거리 (미터)
	DetourIndex         float64      `json:"detour_index"`          // 우회율 (1.0 = 직선)
	Summary             string       `json:"summary"`               // 사람이 읽기 좋은 요약
}

// RouteResponse : 클라이언트에게 반환하는 최종 응답 — 3종 경로 포함
type RouteResponse struct {
	Shortest *RouteDetail `json:"shortest"` // 최단 경로 (거리 기준)
	Balanced *RouteDetail `json:"balanced"` // 균형 경로 (사용자 설정 반영)
	Safe     *RouteDetail `json:"safe"`     // 안심 경로 (안전 최우선)
}

// ============================================================
// 3. NavigationService 구조체 및 생성자
// ============================================================

// NavigationService : Navigation 도메인의 비즈니스 로직 담당
type NavigationService struct {
	repo           SpatialRepository // 공간 데이터 저장소 (DI로 주입)
	bboxPaddingDeg float64           // BBox 여유 범위 (도 단위, 기본 0.01 ≈ 약 1.1km)
	devMode        bool              // true일 때 repo 오류 시 가짜 데이터로 폴백
}

// NewNavigationService : 의존성을 주입받아 서비스 인스턴스 생성
// Handler에서 호출: svc := NewNavigationService(spatialRepo)
func NewNavigationService(repo SpatialRepository) *NavigationService {
	return &NavigationService{
		repo:           repo,
		bboxPaddingDeg: 0.01, // 기본 패딩 약 1.1km
		devMode:        true, // Spatial 레이어 완성 전까지 폴백 허용
	}
}

// ============================================================
// 4. BBox 계산 헬퍼
// ============================================================

// calcBBox : 출발/도착 좌표를 기반으로 탐색 범위(BBox)를 계산
// padding을 더해 경계 근처 노드도 포함시킴
func calcBBox(origin, dest Coordinate, padding float64) (minLat, minLng, maxLat, maxLng float64) {
	minLat = math.Min(origin.Lat, dest.Lat) - padding
	minLng = math.Min(origin.Lng, dest.Lng) - padding
	maxLat = math.Max(origin.Lat, dest.Lat) + padding
	maxLng = math.Max(origin.Lng, dest.Lng) + padding
	return
}

// ============================================================
// 5. 개발/테스트용 가짜 그래프 (Spatial Repository 완성 전 폴백)
//    서울 마포구 일대를 모델링한 소규모 도보 네트워크
// ============================================================

// loadFakeGraphContext : 하드코딩된 테스트 그래프 반환
// spatial/repository.go 구현 완료 후 제거 예정
func loadFakeGraphContext() *Graph {
	g := NewGraph()

	// --- 노드 정의 (서울 마포구 홍대 인근 가상 좌표) ---
	nodes := []*Node{
		{ID: "n1", Lat: 37.5563, Lng: 126.9236, Type: "street"},     // 홍대입구역 2번 출구
		{ID: "n2", Lat: 37.5571, Lng: 126.9250, Type: "street"},     // 일반 교차로
		{ID: "n3", Lat: 37.5580, Lng: 126.9242, Type: "park_entry"}, // 홍대 놀이터 공원 입구
		{ID: "n4", Lat: 37.5588, Lng: 126.9255, Type: "park_exit"},  // 공원 출구
		{ID: "n5", Lat: 37.5595, Lng: 126.9268, Type: "street"},     // 주택가 이면도로
		{ID: "n6", Lat: 37.5602, Lng: 126.9280, Type: "gateway"},    // 사용자 제보 쪽문
	}
	for _, n := range nodes {
		AddNode(g, n)
	}

	// --- 간선 정의 (다양한 EdgeFeatures로 알고리즘 테스트) ---
	edges := []*Edge{
		{
			// n1 → n2: 계단 포함, 조명 양호한 대로
			ID: "e1", FromID: "n1", ToID: "n2",
			Distance: 180.0,
			Features: EdgeFeatures{
				HasStair:     true,
				SlopeGrade:   0.1,
				LightDensity: 0.9,
				CCTVDensity:  0.8,
				IsMainRoad:   true,
			},
		},
		{
			// n1 → n3: 계단 없음, 조명 보통, 이면도로
			ID: "e2", FromID: "n1", ToID: "n3",
			Distance: 220.0,
			Features: EdgeFeatures{
				HasStair:     false,
				SlopeGrade:   0.05,
				LightDensity: 0.5,
				CCTVDensity:  0.4,
				IsMainRoad:   false,
			},
		},
		{
			// n2 → n4: 경사 심함, 조명 불량 (야간 위험 구간)
			ID: "e3", FromID: "n2", ToID: "n4",
			Distance: 150.0,
			Features: EdgeFeatures{
				HasStair:     false,
				SlopeGrade:   0.7,
				LightDensity: 0.2,
				CCTVDensity:  0.1,
				IsMainRoad:   false,
			},
		},
		{
			// n3 → n4: 공원 내부 직선 횡단 (유클리드 거리 기반)
			ID: "e4", FromID: "n3", ToID: "n4",
			Distance: euclideanDistance(nodes[2], nodes[3]),
			Features: EdgeFeatures{
				HasStair:     false,
				SlopeGrade:   0.0,
				LightDensity: 0.6,
				CCTVDensity:  0.3,
				IsMainRoad:   false,
				IsInPark:     true, // 공원 내부 구간 플래그
			},
		},
		{
			// n4 → n5: 가로등 매우 많음, 평탄한 대로
			ID: "e5", FromID: "n4", ToID: "n5",
			Distance: 130.0,
			Features: EdgeFeatures{
				HasStair:     false,
				SlopeGrade:   0.02,
				LightDensity: 0.95,
				CCTVDensity:  0.9,
				IsMainRoad:   true,
			},
		},
		{
			// n5 → n6: 사용자 제보 쪽문 (거리 짧지만 조명 없음)
			ID: "e6", FromID: "n5", ToID: "n6",
			Distance: 60.0,
			Features: EdgeFeatures{
				HasStair:     false,
				SlopeGrade:   0.0,
				LightDensity: 0.1,
				CCTVDensity:  0.0,
				IsMainRoad:   false,
			},
		},
	}
	for _, e := range edges {
		AddEdge(g, e) // 양방향 등록
	}

	return g
}

// ============================================================
// 6. 좌표 기반 최근접 노드 탐색 (인메모리 선형 탐색)
//    Spatial Repository의 FindNearestNodeID가 준비되기 전 폴백으로 사용
//    실서비스에서는 PostGIS KNN 인덱스 쿼리로 대체
// ============================================================

// findNearestNodeInGraph : 그래프 내에서 주어진 좌표와 가장 가까운 노드 ID 반환
// 시간복잡도: O(N) — 노드 수가 수천 개 이하인 경우 충분히 빠름
func findNearestNodeInGraph(lat, lng float64, g *Graph) string {
	minDist := math.Inf(1)
	nearestID := ""

	for id, node := range g.Nodes {
		d := haversineDistance(lat, lng, node.Lat, node.Lng)
		if d < minDist {
			minDist = d
			nearestID = id
		}
	}
	return nearestID
}

// ============================================================
// 7. 입력값 유효성 검사
// ============================================================

// validateRequest : 요청 구조체의 기본 유효성 검사
func validateRequest(req RouteRequest) error {
	// 위경도 범위 검사 (대한민국 대략적 범위)
	validLat := func(lat float64) bool { return lat >= 33.0 && lat <= 43.0 }
	validLng := func(lng float64) bool { return lng >= 124.0 && lng <= 132.0 }

	if !validLat(req.Origin.Lat) || !validLng(req.Origin.Lng) {
		return errors.New("출발지 좌표가 유효 범위(대한민국)를 벗어났습니다")
	}
	if !validLat(req.Destination.Lat) || !validLng(req.Destination.Lng) {
		return errors.New("도착지 좌표가 유효 범위(대한민국)를 벗어났습니다")
	}

	// 출발지 = 도착지 방지
	if req.Origin.Lat == req.Destination.Lat && req.Origin.Lng == req.Destination.Lng {
		return errors.New("출발지와 도착지가 동일합니다")
	}

	// 가중치 범위 검사 (0∼3)
	checkWeight := func(name string, v int) error {
		if v < 0 || v > 3 {
			return fmt.Errorf("%s 가중치는 0∼3 사이여야 합니다 (받은 값: %d)", name, v)
		}
		return nil
	}
	if err := checkWeight("계단 회피(stair_avoidance)", req.CustomWeights.StairAvoidance); err != nil {
		return err
	}
	if err := checkWeight("오르막 회피(slope_avoidance)", req.CustomWeights.SlopeAvoidance); err != nil {
		return err
	}
	if err := checkWeight("안심 경로(safety_priority)", req.CustomWeights.SafetyPriority); err != nil {
		return err
	}
	if err := checkWeight("대로 우선(main_road_prefer)", req.CustomWeights.MainRoadPrefer); err != nil {
		return err
	}

	return nil
}

// ============================================================
// 8. 응답 변환 헬퍼
// ============================================================

// nodesToCoordinates : []*Node → []Coordinate 변환
// 클라이언트(React)가 Polyline을 그리기 위해 좌표 배열만 필요
func nodesToCoordinates(nodes []*Node) []Coordinate {
	coords := make([]Coordinate, 0, len(nodes))
	for _, n := range nodes {
		coords = append(coords, Coordinate{Lat: n.Lat, Lng: n.Lng})
	}
	return coords
}

// buildSummary : RouteResult를 사람이 읽기 쉬운 문자열로 변환
func buildSummary(result *RouteResult) string {
	distStr := ""
	switch {
	case result.TotalDistance >= 1000:
		distStr = fmt.Sprintf("%.2fkm", result.TotalDistance/1000)
	default:
		distStr = fmt.Sprintf("%.0fm", result.TotalDistance)
	}

	waypointCount := 0
	if len(result.Path) > 0 {
		waypointCount = len(result.Path) - 2 // 출발/도착 제외한 경유지
		if waypointCount < 0 {
			waypointCount = 0
		}
	}

	return fmt.Sprintf("총 거리: %s | 우회율: %.2fx | 경유 지점: %d곳",
		distStr,
		result.DetourIndex,
		waypointCount,
	)
}

// routeResultToDetail : RouteResult → RouteDetail 변환
func routeResultToDetail(result *RouteResult) *RouteDetail {
	if result == nil {
		return nil
	}
	return &RouteDetail{
		Path:                nodesToCoordinates(result.Path),
		TotalDistanceMeters: result.TotalDistance,
		DetourIndex:         result.DetourIndex,
		Summary:             buildSummary(result),
	}
}

// ============================================================
// 9. 핵심 비즈니스 로직 — GetRoutes
// ============================================================

// GetRoutes : Navigation 서비스의 메인 진입점
//
// 흐름:
//  1. 요청 유효성 검사
//  2. BBox 계산
//  3. Spatial Repository에서 그래프 로드 (실패 시 가짜 데이터 폴백)
//  4. 출발/도착 좌표 → 최근접 노드 ID 매핑
//  5. Engine의 FindAllRoutes 호출 (3종 병렬 경로 탐색)
//  6. RouteBundle → RouteResponse 변환 후 반환
func (s *NavigationService) GetRoutes(ctx context.Context, req RouteRequest) (*RouteResponse, error) {
	// Step 1: 입력값 유효성 검사
	if err := validateRequest(req); err != nil {
		return nil, fmt.Errorf("요청 유효성 검사 실패: %w", err)
	}

	// Step 2: 탐색 BBox 계산
	minLat, minLng, maxLat, maxLng := calcBBox(req.Origin, req.Destination, s.bboxPaddingDeg)

	// Step 3: Spatial Repository에서 그래프 컨텍스트 로드
	g, err := s.repo.LoadGraphContext(ctx, minLat, minLng, maxLat, maxLng)
	if err != nil {
		if !s.devMode {
			return nil, fmt.Errorf("그래프 데이터 로드 실패: %w", err)
		}
		// 개발 모드: Spatial 레이어 미구현 상태에서 가짜 그래프로 폴백
		g = loadFakeGraphContext()
	}

	if len(g.Nodes) == 0 {
		return nil, errors.New("해당 영역에 경로 데이터가 없습니다. 지원 범위 밖일 수 있습니다")
	}

	// Step 4: 출발/도착 좌표 → 그래프 내 최근접 노드 ID 매핑
	// (실서비스: s.repo.FindNearestNodeID 사용 / 개발 모드: 인메모리 탐색)
	startID, endID := "", ""

	startID = findNearestNodeInGraph(req.Origin.Lat, req.Origin.Lng, g)
	if startID == "" {
		startID, err = s.repo.FindNearestNodeID(ctx, req.Origin.Lat, req.Origin.Lng, g)
		if err != nil {
			return nil, fmt.Errorf("출발지 노드 탐색 실패: %w", err)
		}
	}
	endID = findNearestNodeInGraph(req.Destination.Lat, req.Destination.Lng, g)
	if endID == "" {
		endID, err = s.repo.FindNearestNodeID(ctx, req.Destination.Lat, req.Destination.Lng, g)
		if err != nil {
			return nil, fmt.Errorf("도착지 노드 탐색 실패: %w", err)
		}
	}

	log.Printf("[nav] 출발 노드: %s, 도착 노드: %s", startID, endID)

	if startID == endID {
		log.Printf("[nav] 동일 노드 매핑: startID=%s endID=%s", startID, endID)
		return nil, errors.New("출발지와 도착지가 동일한 노드에 매핑되었습니다.")
	}

	// Step 5: Engine 호출 — 3종 경로 병렬 탐색
	bundle, err := FindAllRoutes(g, startID, endID, req.CustomWeights)
	if err != nil {
		log.Printf("[nav] FindAllRoutes 실패: %v", err)
		return nil, fmt.Errorf("경로 탐색 중 오류 발생: %w", err)
	}

	// Step 6: RouteBundle → RouteResponse 변환
	response := &RouteResponse{
		Shortest: routeResultToDetail(bundle.Shortest),
		Balanced: routeResultToDetail(bundle.Balanced),
		Safe:     routeResultToDetail(bundle.Safe),
	}

	return response, nil
}
