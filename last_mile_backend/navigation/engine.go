// navigation/engine.go
// Last Mile 프로젝트 - 핵심 경로 탐색 엔진
// 담당: 가중치 변환, 병렬 비용 계산, 다익스트라 알고리즘, 공원 기하 연산

package navigation

import (
	"container/heap"
	"errors"
	"math"
	"sync"
)

// ============================================================
// 1. 핵심 데이터 구조체 (메모리 해시 테이블)
// ============================================================

// Node : 지도 위의 교차점, 공원 출입구 등 하나의 점
type Node struct {
	ID  string  // 고유 식별자 (ex: "node_12345")
	Lat float64 // 위도
	Lng float64 // 경도
	// "street" | "park_entry" | "park_exit" | "gateway"
	Type string
}

// EdgeFeatures : 간선(길)이 가진 물리적/안전 속성
type EdgeFeatures struct {
	HasStair     bool    // 계단 포함 여부
	SlopeGrade   float64 // 경사도 (0.0 ~ 1.0, 1.0이 가장 가파름)
	LightDensity float64 // 가로등 밀도 (0.0 ~ 1.0, 1.0이 가장 밝음)
	CCTVDensity  float64 // CCTV 밀도 (0.0 ~ 1.0)
	IsMainRoad   bool    // 대로 여부
	IsInPark     bool    // 공원/광장 내부 구간 여부
}

// Edge : 두 Node 사이의 간선 (길 하나)
type Edge struct {
	ID           string
	FromID       string
	ToID         string
	Distance     float64 // 실제 거리 (미터)
	Features     EdgeFeatures
	ComputedCost float64 // 다익스트라 실행 전 병렬로 계산된 최종 비용
}

// UserWeights : 사용자가 UI에서 선택한 강도 설정 (0=off, 1=하, 2=중, 3=상)
type UserWeights struct {
	StairAvoidance int `json:"stair_avoidance"`  // 계단 회피 강도
	SlopeAvoidance int `json:"slope_avoidance"`  // 오르막 회피 강도
	SafetyPriority int `json:"safety_priority"`  // 안심 경로 (가로등/CCTV) 강도
	MainRoadPrefer int `json:"main_road_prefer"` // 대로 우선 강도
}

// Graph : 전체 도로 네트워크를 메모리에 올린 해시 테이블
type Graph struct {
	Nodes   map[string]*Node   // nodeID → Node 포인터
	AdjList map[string][]*Edge // nodeID → 연결된 Edge 슬라이스
}

// RouteResult : 경로 탐색 최종 결과물
type RouteResult struct {
	Path          []*Node // 경유 노드 순서
	TotalCost     float64 // 다익스트라 누적 비용 (가중치 포함)
	TotalDistance float64 // 실제 물리적 거리 (미터)
	DetourIndex   float64 // 우회율 = TotalDistance / 직선거리 (1.0에 가까울수록 직선)
}

// ============================================================
// 2. 그래프 빌더 유틸리티
// ============================================================

// NewGraph : 빈 그래프 초기화
func NewGraph() *Graph {
	return &Graph{
		Nodes:   make(map[string]*Node),
		AdjList: make(map[string][]*Edge),
	}
}

// cloneGraph : FindAllRoutes의 병렬 고루틴에서 각자 독립적인 그래프 사본을 사용하기 위한 복사
// Edge의 ComputedCost 필드를 고루틴별로 분리하여 data race 방지
func cloneGraph(g *Graph) *Graph {
	newG := NewGraph()

	// Node는 읽기 전용이므로 포인터 공유 OK
	for id, node := range g.Nodes {
		newG.Nodes[id] = node
	}

	// Edge는 ComputedCost를 각 고루틴이 독립적으로 써야 하므로 값 복사
	for id, edges := range g.AdjList {
		cloned := make([]*Edge, len(edges))
		for i, e := range edges {
			copied := *e // 구조체 값 복사 → ComputedCost 필드 분리
			cloned[i] = &copied
		}
		newG.AdjList[id] = cloned
	}

	return newG
}

// AddNode : 그래프에 노드 추가
func AddNode(g *Graph, n *Node) {
	g.Nodes[n.ID] = n
}

// AddEdge : 그래프에 간선 추가 (양방향)
// 보행 경로는 기본적으로 양방향이므로 역방향 Edge도 함께 등록
func AddEdge(g *Graph, e *Edge) {
	g.AdjList[e.FromID] = append(g.AdjList[e.FromID], e)

	// 역방향 Edge 생성 (동일 속성, ID에 "_rev" 접미사)
	reverse := &Edge{
		ID:       e.ID + "_rev",
		FromID:   e.ToID,
		ToID:     e.FromID,
		Distance: e.Distance,
		Features: e.Features,
	}
	g.AdjList[e.ToID] = append(g.AdjList[e.ToID], reverse)
}

// ============================================================
// 3. 강도(상/중/하) → 페널티 계수 변환
// ============================================================

// intensityToCoefficient : 사용자 입력 강도(0∼3)를 페널티 계수로 변환
//
//	3 (상) → 5.0  : 해당 요소가 포함된 간선 비용을 ~6배 증폭
//	2 (중) → 2.0  : ~3배
//	1 (하) → 0.5  : ~1.5배 (약한 회피)
//	0 (off)→ 0.0  : 가중치 미적용
func intensityToCoefficient(level int) float64 {
	switch level {
	case 3:
		return 5.0
	case 2:
		return 2.0
	case 1:
		return 0.5
	default: // 0 또는 범위 외
		return 0.0
	}
}

// ============================================================
// 4. 동적 비용 함수 (README의 핵심 수식)
// Total_Cost = Distance × (1 + Σ(Feature_Penalty × User_Intensity))
// ============================================================

// applyWeightsToEdge : 특정 간선에 사용자 가중치를 적용하여 최종 비용 반환
//
// 페널티 항목별 기준:
//   - 계단(HasStair)       : 계단 존재 시 계수 전체 부과
//   - 경사(SlopeGrade)     : 경사도(0∼1)에 비례
//   - 안전(조명/CCTV)       : 밀도 낮을수록 페널티 (1 - density)
//   - 대로 우선             : 대로가 아닐 경우 페널티
func applyWeightsToEdge(e *Edge, w UserWeights) float64 {
	penaltySum := 0.0

	// 계단 회피: 계단이 있을 때만 페널티 부과
	if e.Features.HasStair {
		penaltySum += intensityToCoefficient(w.StairAvoidance) * 1.0
	}

	// 오르막 회피: 경사도에 비례 (SlopeGrade 0∼1)
	penaltySum += intensityToCoefficient(w.SlopeAvoidance) * e.Features.SlopeGrade

	// 안심 경로: 가로등/CCTV 밀도가 낮을수록 페널티
	// (1 - density) → 밀도 0.0이면 계수 전체, 1.0이면 페널티 없음
	safetyCoeff := intensityToCoefficient(w.SafetyPriority)
	lightPenalty := safetyCoeff * (1.0 - e.Features.LightDensity)
	cctvPenalty := safetyCoeff * (1.0 - e.Features.CCTVDensity)
	// 안전 페널티는 두 요소의 평균으로 계산
	penaltySum += (lightPenalty + cctvPenalty) / 2.0

	// 대로 우선: 대로가 아닐 경우 페널티
	if !e.Features.IsMainRoad {
		penaltySum += intensityToCoefficient(w.MainRoadPrefer) * 0.3
	}

	// README 수식: Total_Cost = Distance × (1 + Σ penalties)
	return e.Distance * (1.0 + penaltySum)
}

// ============================================================
// 5. goroutine 병렬 가중치 계산
// 모든 Edge의 ComputedCost를 고루틴으로 동시에 계산
// ============================================================

// computeAllEdgeCosts : 그래프의 모든 간선 비용을 goroutine으로 병렬 계산
// sync.WaitGroup으로 모든 고루틴 완료를 보장
func computeAllEdgeCosts(g *Graph, w UserWeights) {
	var wg sync.WaitGroup

	for _, edges := range g.AdjList {
		for _, edge := range edges {
			wg.Add(1)
			// 클로저 캡처 문제 방지를 위해 로컬 변수로 복사
			e := edge
			go func() {
				defer wg.Done()
				e.ComputedCost = applyWeightsToEdge(e, w)
			}()
		}
	}

	wg.Wait() // 모든 고루틴 완료 대기
}

// ============================================================
// 6. 기하 연산 (공원/광장 Polygon 횡단 지원)
// ============================================================

const earthRadiusMeters = 6_371_000.0 // 지구 반지름 (미터)

// haversineDistance : 두 위경도 좌표 사이의 실제 지구 표면 거리 (미터)
// 도로 간선의 기본 거리 계산에 사용
func haversineDistance(lat1, lng1, lat2, lng2 float64) float64 {
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0

	lat1Rad := lat1 * math.Pi / 180.0
	lat2Rad := lat2 * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(dLng/2)*math.Sin(dLng/2)

	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusMeters * c
}

// euclideanDistance : 두 Node 사이의 유클리드 직선 거리 (도 단위 → 근사 미터)
// 공원 내부 진입점(Entry) → 진출점(Exit) 직선 경로 계산에 사용
// 소규모 공원(수 km 이내)에서는 하버사인보다 빠르고 충분히 정확함
func euclideanDistance(a, b *Node) float64 {
	// 위도 1도 ≈ 111,320m, 경도 1도는 위도에 따라 다름
	latMetersPerDeg := 111_320.0
	lngMetersPerDeg := 111_320.0 * math.Cos(a.Lat*math.Pi/180.0)

	dY := (b.Lat - a.Lat) * latMetersPerDeg
	dX := (b.Lng - a.Lng) * lngMetersPerDeg

	return math.Sqrt(dX*dX + dY*dY)
}

// parkTraversalCost : 공원 진입점 → 진출점 비용 계산
// 장애물이 없다면 유클리드 직선 거리로 계산 (README 명세)
// features: 공원 내부 Edge의 안전 속성 (가로등 밀도 등 반영)
func parkTraversalCost(entry, exit *Node, w UserWeights, features EdgeFeatures) float64 {
	dist := euclideanDistance(entry, exit)

	// 공원 내부 가상 Edge 생성 후 비용 함수 적용
	parkEdge := &Edge{
		Distance: dist,
		Features: features,
	}
	return applyWeightsToEdge(parkEdge, w)
}

// ============================================================
// 7. 다익스트라 우선순위 큐 (container/heap 구현)
// ============================================================

// heapItem : 우선순위 큐의 원소
type heapItem struct {
	nodeID string
	cost   float64
	index  int // heap.Interface 내부 인덱스 관리용
}

// priorityQueue : min-heap (비용 기준 오름차순)
type priorityQueue []*heapItem

func (pq priorityQueue) Len() int { return len(pq) }

func (pq priorityQueue) Less(i, j int) bool {
	return pq[i].cost < pq[j].cost // 비용이 낮을수록 우선
}

func (pq priorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}

func (pq *priorityQueue) Push(x interface{}) {
	n := len(*pq)
	item := x.(*heapItem)
	item.index = n
	*pq = append(*pq, item)
}

func (pq *priorityQueue) Pop() interface{} {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil  // GC를 위해 nil 처리
	item.index = -1 // 큐 밖으로 나왔음을 표시
	*pq = old[:n-1]
	return item
}

// ============================================================
// 8. 핵심 다익스트라 알고리즘
// ============================================================

// dijkstra : 내부 구현 — 가중치가 적용된 그래프에서 최적 경로 탐색
//
//   - g        : 가중치 계산이 완료된 그래프 (ComputedCost가 채워진 상태)
//   - startID  : 출발 노드 ID
//   - endID    : 도착 노드 ID
//
// 반환: (경로 노드 슬라이스, 누적 비용, 실제 거리)
func dijkstra(g *Graph, startID, endID string) ([]*Node, float64, float64, error) {
	// 거리(비용) 테이블 초기화 — 모든 노드를 무한대로
	dist := make(map[string]float64, len(g.Nodes))
	realDist := make(map[string]float64, len(g.Nodes)) // 실제 미터 거리 누적
	prev := make(map[string]string, len(g.Nodes))      // 경로 역추적용

	for id := range g.Nodes {
		dist[id] = math.Inf(1)
		realDist[id] = 0
	}
	dist[startID] = 0

	// 우선순위 큐 초기화
	pq := &priorityQueue{
		{nodeID: startID, cost: 0},
	}
	heap.Init(pq)

	visited := make(map[string]bool)

	for pq.Len() > 0 {
		// 현재 비용이 가장 낮은 노드 꺼내기
		current := heap.Pop(pq).(*heapItem)
		currentID := current.nodeID

		// 이미 방문한 노드 스킵
		if visited[currentID] {
			continue
		}
		visited[currentID] = true

		// 목적지 도달 시 즉시 종료 (Early Exit 최적화)
		if currentID == endID {
			break
		}

		// 인접 간선 순회
		for _, edge := range g.AdjList[currentID] {
			neighborID := edge.ToID

			if visited[neighborID] {
				continue
			}

			// 새로운 누적 비용 계산
			newCost := dist[currentID] + edge.ComputedCost
			newRealDist := realDist[currentID] + edge.Distance

			if newCost < dist[neighborID] {
				dist[neighborID] = newCost
				realDist[neighborID] = newRealDist
				prev[neighborID] = currentID

				heap.Push(pq, &heapItem{
					nodeID: neighborID,
					cost:   newCost,
				})
			}
		}
	}

	// 도착지에 도달하지 못한 경우
	if math.IsInf(dist[endID], 1) {
		return nil, 0, 0, errors.New("경로를 찾을 수 없습니다: 출발지와 도착지가 연결되어 있지 않습니다")
	}

	// 경로 역추적 (도착지 → 출발지 순으로 쌓은 뒤 뒤집기)
	path := reconstructPath(prev, g.Nodes, startID, endID)

	return path, dist[endID], realDist[endID], nil
}

// reconstructPath : prev 맵을 이용해 최적 경로를 역추적하여 노드 슬라이스 반환
func reconstructPath(
	prev map[string]string,
	nodes map[string]*Node,
	startID, endID string,
) []*Node {
	var path []*Node
	current := endID

	for current != "" {
		if node, ok := nodes[current]; ok {
			path = append(path, node)
		}
		current = prev[current]
	}

	// 역순으로 쌓였으므로 뒤집기
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}

	return path
}

// ============================================================
// 9. 우회율(DetourIndex) 계산
// ============================================================

// calcDetourIndex : 실제 경로 거리 / 출발-도착 직선 거리
// 1.0에 가까울수록 직선, 값이 클수록 많이 우회
func calcDetourIndex(path []*Node, totalDistance float64) float64 {
	if len(path) < 2 {
		return 1.0
	}
	start := path[0]
	end := path[len(path)-1]
	straightLine := haversineDistance(start.Lat, start.Lng, end.Lat, end.Lng)

	if straightLine == 0 {
		return 1.0
	}
	return totalDistance / straightLine
}

// ============================================================
// 10. 공개 API — 3종 경로 탐색 함수
// ============================================================

// FindRoute : 사용자 가중치를 그대로 적용하는 기본 경로 탐색
// navigation/service.go에서 직접 호출하는 진입점
func FindRoute(g *Graph, startID, endID string, weights UserWeights) (*RouteResult, error) {
	if _, ok := g.Nodes[startID]; !ok {
		return nil, errors.New("출발 노드가 그래프에 존재하지 않습니다: " + startID)
	}
	if _, ok := g.Nodes[endID]; !ok {
		return nil, errors.New("도착 노드가 그래프에 존재하지 않습니다: " + endID)
	}

	// Step 1: 모든 Edge 비용을 goroutine으로 병렬 계산
	computeAllEdgeCosts(g, weights)

	// Step 2: 다익스트라 실행
	path, totalCost, totalDist, err := dijkstra(g, startID, endID)
	if err != nil {
		return nil, err
	}

	return &RouteResult{
		Path:          path,
		TotalCost:     totalCost,
		TotalDistance: totalDist,
		DetourIndex:   calcDetourIndex(path, totalDist),
	}, nil
}

// FindShortestRoute : [최단 경로] 거리만을 기준으로 탐색 (모든 가중치 무시)
// 사용자 설정에 관계없이 순수 최단 거리 경로 반환
func FindShortestRoute(g *Graph, startID, endID string) (*RouteResult, error) {
	neutralWeights := UserWeights{
		StairAvoidance: 0,
		SlopeAvoidance: 0,
		SafetyPriority: 0,
		MainRoadPrefer: 0,
	}
	return FindRoute(g, startID, endID, neutralWeights)
}

// FindBalancedRoute : [균형 경로] 사용자 설정을 그대로 반영한 최적 경로
// README의 메인 시나리오 — 사용자 맞춤 경로
func FindBalancedRoute(g *Graph, startID, endID string, weights UserWeights) (*RouteResult, error) {
	return FindRoute(g, startID, endID, weights)
}

// FindSafeRoute : [안심 경로] 안전 최우선 — 가로등·CCTV·계단 회피를 최대로 강제
// 야간이나 안전 취약 구역 통행 시 사용
func FindSafeRoute(g *Graph, startID, endID string, baseWeights UserWeights) (*RouteResult, error) {
	safeWeights := baseWeights
	safeWeights.SafetyPriority = 3 // 안심 경로: 최대 강도
	safeWeights.StairAvoidance = 3 // 계단 완전 회피
	safeWeights.SlopeAvoidance = 2 // 오르막 중간 회피 (안전과 현실성 균형)
	return FindRoute(g, startID, endID, safeWeights)
}

// ============================================================
// 11. 배치 경로 탐색 — 3종 경로를 한 번에 계산
// ============================================================

// RouteBundle : 3종 경로 결과를 하나로 묶은 응답 구조체
// navigation/service.go → handler.go → 클라이언트로 전달
type RouteBundle struct {
	Shortest *RouteResult
	Balanced *RouteResult
	Safe     *RouteResult
}

// FindAllRoutes : 최단/균형/안심 3종 경로를 병렬로 한꺼번에 계산
// goroutine으로 동시 실행하여 응답 속도 최적화
func FindAllRoutes(g *Graph, startID, endID string, weights UserWeights) (*RouteBundle, error) {
	type result struct {
		route    *RouteResult
		err      error
		routeKey string
	}

	resultCh := make(chan result, 3)

	// 3종 경로를 각각 goroutine으로 병렬 실행
	go func() {
		r, err := FindShortestRoute(cloneGraph(g), startID, endID)
		resultCh <- result{route: r, err: err, routeKey: "shortest"}
	}()

	go func() {
		r, err := FindBalancedRoute(cloneGraph(g), startID, endID, weights)
		resultCh <- result{route: r, err: err, routeKey: "balanced"}
	}()

	go func() {
		r, err := FindSafeRoute(cloneGraph(g), startID, endID, weights)
		resultCh <- result{route: r, err: err, routeKey: "safe"}
	}()

	bundle := &RouteBundle{}

	// 3개의 결과를 모두 수신
	for i := 0; i < 3; i++ {
		res := <-resultCh
		if res.err != nil {
			return nil, res.err
		}
		switch res.routeKey {
		case "shortest":
			bundle.Shortest = res.route
		case "balanced":
			bundle.Balanced = res.route
		case "safe":
			bundle.Safe = res.route
		}
	}

	return bundle, nil
}
