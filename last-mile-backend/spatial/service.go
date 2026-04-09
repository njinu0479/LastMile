// spatial/service.go
// Last Mile 프로젝트 — Spatial 도메인 비즈니스 로직 레이어
//
// 역할:
//   - Repository를 호출해 공간 데이터를 가져오고 가공
//   - 사용자 제보(게이트웨이) 처리 및 관리자 승인 흐름 관리
//   - 네이버 지명 검색 API 클라이언트 호출
//   - 공원 내부 가시 그래프(Visibility Graph) 계산

package spatial

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"last_mile_backend/navigation"
)

// ============================================================
// 1. 추가 Repository 인터페이스 (service.go 전용 계약)
//    repository.go의 PostgresRepository가 이를 구현
// ============================================================

// GatewayRepository : 게이트웨이 CRUD 계약
type GatewayRepository interface {
	// CreateGateway : 새 제보 저장 (status = pending)
	CreateGateway(ctx context.Context, gw *Gateway) (*Gateway, error)

	// CountPendingGatewaysByReporter : 사용자(제보자) 당 pending(대기) 제보 개수
	CountPendingGatewaysByReporter(ctx context.Context, reporterID string) (int, error)

	// UpdateGatewayStatus : 관리자 승인/거부 상태 변경
	UpdateGatewayStatus(ctx context.Context, id, status string, reviewerID string) error

	// GetGatewayByID : 단건 조회
	GetGatewayByID(ctx context.Context, id string) (*Gateway, error)

	// ListPendingGateways : 검토 대기 중인 제보 목록 (관리자용)
	ListPendingGateways(ctx context.Context) ([]*Gateway, error)
	// ListGateways : 상태별/전체 제보 목록 (관리자용)
	ListGateways(ctx context.Context, status string) ([]*Gateway, error)

	// ListGatewaysByReporter : 사용자(제보자) 본인 제보 목록 (기록/이력용)
	ListGatewaysByReporter(ctx context.Context, reporterID string, status string) ([]*Gateway, error)

	// AddGatewayEvent : 게이트웨이 이벤트 로그 추가
	AddGatewayEvent(ctx context.Context, gatewayID, eventType, actorID, reason string) error
	// ListGatewayEvents : 게이트웨이 이벤트 로그 조회
	ListGatewayEvents(ctx context.Context, gatewayID string) ([]*GatewayEvent, error)
}

// HTTPStatusError : handler에서 HTTP 상태코드를 정확히 내려주기 위한 에러 타입
type HTTPStatusError struct {
	Status  int
	Message string
}

func (e *HTTPStatusError) Error() string { return e.Message }
func (e *HTTPStatusError) StatusCode() int {
	return e.Status
}

// AreaRepository : 공원/광장 공간 데이터 계약
type AreaRepository interface {
	// GetAreaGeometry : 공원 경계, 장애물, 출입구 좌표 반환
	GetAreaGeometry(ctx context.Context, areaID string) (*AreaGeometry, error)
}

// SpatialServiceRepository : service.go가 필요로 하는 모든 Repository 능력을 묶은 인터페이스
// PostgresRepository가 이 인터페이스 전체를 구현
type SpatialServiceRepository interface {
	navigation.SpatialRepository // LoadGraphContext, FindNearestNodeID
	GatewayRepository
	AreaRepository
	FetchAdminSafetyMapData(ctx context.Context, minLat, minLng, maxLat, maxLng float64, limit int) (*AdminSafetyMapResponse, error)

	// ApplyGatewayGraph : approved gateway를 노드/엣지에 실제 반영(또는 비활성화)
	ApplyGatewayGraph(ctx context.Context, gw *Gateway, active bool) error

	// Admin graph edit
	CreateGraphNode(ctx context.Context, lat, lng float64, nodeType string) (*navigation.Node, error)
	DeactivateGraphNode(ctx context.Context, nodeID string) error
	CreateGraphEdge(ctx context.Context, fromID, toID string) (*navigation.Edge, error)
	DeactivateGraphEdge(ctx context.Context, edgeID string) error
}

// ============================================================
// 2. 도메인 모델 구조체
// ============================================================

// Gateway : 사용자가 제보한 쪽문/출입구/지하도 등
type Gateway struct {
	ID             string                 `db:"id"          json:"id"`
	Lat            float64                `db:"lat"         json:"lat"`
	Lng            float64                `db:"lng"         json:"lng"`
	Type           string                 `db:"type"        json:"type"`
	Status         string                 `db:"status"      json:"status"`
	Properties     map[string]interface{} `db:"-"           json:"properties"` // JSONB라 별도 처리
	ReportedBy     string                 `db:"reported_by" json:"reported_by,omitempty"`
	ReviewedBy     string                 `db:"reviewed_by" json:"reviewed_by,omitempty"`
	CreatedAt      time.Time              `db:"created_at"  json:"created_at"`
	UpdatedAt      time.Time              `db:"updated_at"  json:"updated_at"`
	DecisionReason string                 `db:"-"           json:"decision_reason,omitempty"`
	DecisionAt     *time.Time             `db:"-"           json:"decision_at,omitempty"`
	// Name, Description 제거 (스키마에 없는 컬럼)
}

// GatewayEvent : 게이트웨이 제보/검토 이벤트 로그
type GatewayEvent struct {
	ID        string    `json:"id"`
	GatewayID string    `json:"gateway_id"`
	EventType string    `json:"event_type"`
	ActorID   string    `json:"actor_id,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// AreaGeometry : 공원/광장의 공간 구조 전체
type AreaGeometry struct {
	AreaID    string         `json:"area_id"`
	Name      string         `json:"name"`
	Boundary  []Coordinate   `json:"boundary"`  // 외곽 경계 좌표 목록
	Obstacles [][]Coordinate `json:"obstacles"` // 내부 장애물 폴리곤 목록
	Gateways  []Coordinate   `json:"gateways"`  // 출입 가능 통로 좌표
}

// Coordinate : 위경도 좌표 (navigation 패키지와 동일 구조, 패키지 분리 유지)
type Coordinate struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// AdminSafetyMapResponse : 관리자용 — DB에 반영된 CCTV·계단 간선·경사 간선/샘플 미리보기
type AdminSafetyMapResponse struct {
	MinLat float64 `json:"min_lat"`
	MinLng float64 `json:"min_lng"`
	MaxLat float64 `json:"max_lat"`
	MaxLng float64 `json:"max_lng"`
	Limit  int     `json:"limit"`

	CCTV           []AdminSafetyMapCCTV        `json:"cctv"`
	SecurityLights []AdminSafetyMapLight       `json:"security_lights"`
	StairEdges     []AdminSafetyMapEdgeSegment `json:"stair_edges"`
	SlopeEdges     []AdminSafetyMapEdgeSegment `json:"slope_edges"`
	SlopeSamples   []AdminSafetyMapSlopeSample `json:"slope_sample_points"`
}

// AdminSafetyMapCCTV : cctv_points 한 행
type AdminSafetyMapCCTV struct {
	Lat     float64 `json:"lat" db:"lat"`
	Lng     float64 `json:"lng" db:"lng"`
	Purpose string  `json:"purpose" db:"purpose"`
}

// AdminSafetyMapLight : security_lights 한 행 (가로등·보안등)
type AdminSafetyMapLight struct {
	Lat         float64 `json:"lat" db:"lat"`
	Lng         float64 `json:"lng" db:"lng"`
	InstallType string  `json:"install_type" db:"install_type"`
	Address     string  `json:"address" db:"address"`
	MgmtOrg     string  `json:"mgmt_org" db:"mgmt_org"`
}

// AdminSafetyMapEdgeSegment : edges + 노드 좌표 (지도 선분)
type AdminSafetyMapEdgeSegment struct {
	ID         string  `json:"id" db:"id"`
	ALat       float64 `json:"a_lat" db:"a_lat"`
	ALng       float64 `json:"a_lng" db:"a_lng"`
	BLat       float64 `json:"b_lat" db:"b_lat"`
	BLng       float64 `json:"b_lng" db:"b_lng"`
	SlopeGrade float64 `json:"slope_grade,omitempty" db:"slope_grade"`
}

// AdminSafetyMapSlopeSample : slope_samples 한 점
type AdminSafetyMapSlopeSample struct {
	Lat      float64 `json:"lat" db:"lat"`
	Lng      float64 `json:"lng" db:"lng"`
	SlopeDeg float64 `json:"slope_deg" db:"slope_deg"`
}

// GraphContextResponse : GET /graph-context 응답 구조체
type GraphContextResponse struct {
	NodeCount int        `json:"node_count"`
	EdgeCount int        `json:"edge_count"`
	BBox      BBoxInfo   `json:"bbox"`
	Nodes     []NodeInfo `json:"nodes"`
	Edges     []EdgeInfo `json:"edges"`
}

// BBoxInfo : 요청된 탐색 영역 정보
type BBoxInfo struct {
	MinLat float64 `json:"min_lat"`
	MinLng float64 `json:"min_lng"`
	MaxLat float64 `json:"max_lat"`
	MaxLng float64 `json:"max_lng"`
}

// NodeInfo : 클라이언트 응답용 노드 정보 (navigation.Node의 JSON 형태)
type NodeInfo struct {
	ID   string  `json:"id"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
	Type string  `json:"type"`
}

// EdgeInfo : 클라이언트 응답용 엣지 정보
type EdgeInfo struct {
	ID             string                  `json:"id"`
	FromID         string                  `json:"from_id"`
	ToID           string                  `json:"to_id"`
	DistanceMeters float64                 `json:"distance_meters"`
	Features       navigation.EdgeFeatures `json:"features"`
}

// VisibilityGraphResponse : GET /areas/:id/visibility-graph 응답
type VisibilityGraphResponse struct {
	AreaID         string       `json:"area_id"`
	EntryID        string       `json:"entry_id"`
	ExitID         string       `json:"exit_id"`
	PathCoords     []Coordinate `json:"path_coords"` // 직선 또는 장애물 우회 경로
	DistanceMeters float64      `json:"distance_meters"`
	IsDirectLine   bool         `json:"is_direct_line"` // 직선 가시 여부
}

// ============================================================
// 3. 네이버 지명 검색 API 클라이언트
// ============================================================

// NaverSearchClient : 네이버 Local Search API 래퍼
type NaverSearchClient struct {
	httpClient   *http.Client
	clientID     string // 환경변수 NAVER_CLIENT_ID
	clientSecret string // 환경변수 NAVER_CLIENT_SECRET
	baseURL      string
}

// NaverSearchResult : 네이버 검색 API 응답 내 단건 항목
type NaverSearchResult struct {
	Title    string `json:"title"`       // 장소명 (HTML 태그 포함 가능)
	Address  string `json:"address"`     // 지번 주소
	RoadAddr string `json:"roadAddress"` // 도로명 주소
	// 네이버 Local Search의 mapx/mapy는 TM128(KATECH) 좌표일 수 있어 클라이언트에서 변환이 필요하다.
	Tm128X   float64 `json:"tm128_x"`  // 경도(X) 계열
	Tm128Y   float64 `json:"tm128_y"`  // 위도(Y) 계열
	Lat      float64 `json:"lat"`      // (옵션) 위도 — 클라이언트에서 재계산 권장
	Lng      float64 `json:"lng"`      // (옵션) 경도 — 클라이언트에서 재계산 권장
	Category string  `json:"category"` // 업종 카테고리
}

// naverAPIResponse : 네이버 Local Search API 원본 응답
type naverAPIResponse struct {
	Total   int            `json:"total"`
	Start   int            `json:"start"`
	Display int            `json:"display"`
	Items   []naverAPIItem `json:"items"`
}

// naverAPIItem : 네이버 API 원본 아이템 (mapx/mapy가 정수형 문자열로 옴)
type naverAPIItem struct {
	Title       string `json:"title"`
	Link        string `json:"link"`
	Category    string `json:"category"`
	Address     string `json:"address"`
	RoadAddress string `json:"roadAddress"`
	// 네이버는 좌표를 KATECH 계(정수) 문자열로 반환 → 변환 필요
	// mapx: 경도 × 10^7, mapy: 위도 × 10^7
	Mapx string `json:"mapx"`
	Mapy string `json:"mapy"`
}

// NewNaverSearchClient : 환경변수에서 인증 정보를 읽어 클라이언트 생성
func NewNaverSearchClient() (*NaverSearchClient, error) {
	clientID := os.Getenv("NAVER_CLIENT_ID")
	clientSecret := os.Getenv("NAVER_CLIENT_SECRET")

	if clientID == "" || clientSecret == "" {
		return nil, errors.New(
			"네이버 API 인증 정보 누락: 환경변수 NAVER_CLIENT_ID, NAVER_CLIENT_SECRET 설정 필요",
		)
	}

	return &NaverSearchClient{
		httpClient: &http.Client{
			Timeout: 5 * time.Second, // 외부 API 타임아웃
		},
		clientID:     clientID,
		clientSecret: clientSecret,
		baseURL:      "https://openapi.naver.com/v1/search/local.json",
	}, nil
}

// Search : 네이버 Local Search API 호출
//
// 보안:
//   - query는 url.QueryEscape로 인코딩 (URL Injection 방지)
//   - 인증 헤더는 X-Naver-Client-Id / X-Naver-Client-Secret (Bearer 아님)
//
// 반환: []NaverSearchResult (좌표 변환 완료)
func (c *NaverSearchClient) Search(ctx context.Context, query string) ([]NaverSearchResult, error) {
	if query == "" {
		return nil, errors.New("검색어가 비어있습니다")
	}

	// 쿼리 파라미터 안전하게 조립 (문자열 직접 연결 금지)
	params := url.Values{}
	params.Set("query", query) // url.Values.Set이 내부적으로 인코딩 처리
	// 상위 N개만 받으면 정답 후보(역/행정구역)가 잘릴 수 있음.
	// 충분히 많이 받아서 서버에서 재랭킹 후 5개만 내려준다.
	params.Set("display", "30")
	params.Set("sort", "sim") // 유사도(정확도) 기반

	reqURL := c.baseURL + "?" + params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("네이버 API 요청 생성 실패: %w", err)
	}

	// 네이버 API 인증 헤더
	req.Header.Set("X-Naver-Client-Id", c.clientID)
	req.Header.Set("X-Naver-Client-Secret", c.clientSecret)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("네이버 API 호출 실패: %w", err)
	}
	defer resp.Body.Close()

	// 응답 크기 제한 (악의적 대용량 응답 방어)
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1MB
	if err != nil {
		return nil, fmt.Errorf("네이버 API 응답 읽기 실패: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("네이버 API 오류 응답 (HTTP %d): %s",
			resp.StatusCode, string(body))
	}

	var apiResp naverAPIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("네이버 API 응답 파싱 실패: %w", err)
	}

	return convertNaverItems(apiResp.Items), nil
}

// convertNaverItems : 네이버 API 원본 아이템 → 내부 결과 구조체 변환
// mapx/mapy (KATECH 정수 문자열) → WGS84 위경도 변환
func convertNaverItems(items []naverAPIItem) []NaverSearchResult {
	results := make([]NaverSearchResult, 0, len(items))
	for _, item := range items {
		// Naver Local Search의 mapx/mapy는 보통 WGS84 * 1e7 정수 문자열로 내려온다.
		// (과거 문서/환경에 따라 TM128으로 오해하기 쉬움)
		rawY, rawX := parseNaverTM128(item.Mapy, item.Mapx)
		lat, lng := 0.0, 0.0
		if rawX > 1000 && rawY > 1000 {
			// WGS84 * 1e7 → degrees
			lat = rawY / 1e7
			lng = rawX / 1e7
		}
		results = append(results, NaverSearchResult{
			Title:    stripHTMLTags(item.Title),
			Address:  item.Address,
			RoadAddr: item.RoadAddress,
			Category: item.Category,
			// rawX/rawY는 원본 mapx/mapy를 그대로 유지 (클라이언트 호환용)
			Tm128X: rawX,
			Tm128Y: rawY,
			Lat:    lat,
			Lng:    lng,
		})
	}
	return results
}

// parseNaverTM128 : 네이버 mapx/mapy 문자열 → float64(TM128) 파싱
func parseNaverTM128(mapy, mapx string) (y, x float64) {
	parseFloat := func(s string) float64 {
		if s == "" {
			return 0
		}
		var v float64
		fmt.Sscanf(s, "%f", &v)
		return v
	}
	return parseFloat(mapy), parseFloat(mapx)
}

// stripHTMLTags : 네이버 API 응답의 <b> 등 HTML 태그 제거
func stripHTMLTags(s string) string {
	inTag := false
	result := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			result = append(result, r)
		}
	}
	return string(result)
}

// ============================================================
// 4. SpatialService 구조체 및 생성자
// ============================================================

// SpatialService : Spatial 도메인 비즈니스 로직
type SpatialService struct {
	repo        SpatialServiceRepository
	naverClient *NaverSearchClient
}

// NewSpatialService : 의존성 주입으로 서비스 생성
//
// 호출 예시 (main.go):
//
//	repo := spatial.NewPostgresRepository(db)
//	naverClient, _ := spatial.NewNaverSearchClient()
//	svc := spatial.NewSpatialService(repo, naverClient)
func NewSpatialService(
	repo SpatialServiceRepository,
	naverClient *NaverSearchClient,
) *SpatialService {
	return &SpatialService{
		repo:        repo,
		naverClient: naverClient,
	}
}

// ============================================================
// 5. GetGraphContext : BBox 그래프 데이터 조회
// ============================================================

// GetGraphContext : BBox 내 노드/엣지를 로드하여 응답 구조체로 변환
//
// navigation/engine.go의 FindAllRoutes 호출 전,
// 클라이언트가 해당 구역의 그래프 구조를 미리 확인하거나
// 프론트엔드 디버깅 용도로 사용
func (s *SpatialService) GetGraphContext(
	ctx context.Context,
	minLat, minLng, maxLat, maxLng float64,
) (*GraphContextResponse, error) {
	g, err := s.repo.LoadGraphContext(ctx, minLat, minLng, maxLat, maxLng)
	if err != nil {
		return nil, fmt.Errorf("그래프 컨텍스트 로드 실패: %w", err)
	}

	// navigation.Graph → 응답 구조체 변환
	nodes := make([]NodeInfo, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		nodes = append(nodes, NodeInfo{
			ID:   n.ID,
			Lat:  n.Lat,
			Lng:  n.Lng,
			Type: n.Type,
		})
	}

	edgeSet := make(map[string]bool) // 중복 제거 (양방향 엣지 중 한 방향만)
	edges := make([]EdgeInfo, 0)
	for _, adjEdges := range g.AdjList {
		for _, e := range adjEdges {
			// "_rev" 접미사(역방향)는 제외하여 단방향 표현만 반환
			if len(e.ID) > 4 && e.ID[len(e.ID)-4:] == "_rev" {
				continue
			}
			if edgeSet[e.ID] {
				continue
			}
			edgeSet[e.ID] = true
			edges = append(edges, EdgeInfo{
				ID:             e.ID,
				FromID:         e.FromID,
				ToID:           e.ToID,
				DistanceMeters: e.Distance,
				Features:       e.Features,
			})
		}
	}

	return &GraphContextResponse{
		NodeCount: len(nodes),
		EdgeCount: len(edges),
		BBox: BBoxInfo{
			MinLat: minLat, MinLng: minLng,
			MaxLat: maxLat, MaxLng: maxLng,
		},
		Nodes: nodes,
		Edges: edges,
	}, nil
}

// GetAdminSafetyMap : 관리자 — BBox 안 CCTV·security_lights·계단 간선·경사 간선·경사 샘플 점 조회
func (s *SpatialService) GetAdminSafetyMap(
	ctx context.Context,
	minLat, minLng, maxLat, maxLng float64,
	limit int,
) (*AdminSafetyMapResponse, error) {
	if limit <= 0 {
		limit = 15000
	}
	const adminSafetyMapMaxLimit = 50000
	if limit > adminSafetyMapMaxLimit {
		limit = adminSafetyMapMaxLimit
	}
	return s.repo.FetchAdminSafetyMapData(ctx, minLat, minLng, maxLat, maxLng, limit)
}

// ============================================================
// 6. CreateGateway : 사용자 제보 등록
// ============================================================

// CreateGatewayRequest : POST /gateways 요청 바디
type CreateGatewayRequest struct {
	Lat        float64                `json:"lat"`
	Lng        float64                `json:"lng"`
	PathCoords []Coordinate           `json:"path_coords"`
	Type       string                 `json:"type"`
	Properties map[string]interface{} `json:"properties"`
}

// CreateGateway : 사용자 제보 게이트웨이를 pending 상태로 저장
//
// README 명세:
//   - 초기 상태는 반드시 'pending'
//   - 관리자가 'approved'로 변경해야만 navigation 엔진 그래프에 합류
func (s *SpatialService) CreateGateway(
	ctx context.Context,
	req CreateGatewayRequest,
	reporterID string,
) (*Gateway, error) {
	// 유효성 검사
	if err := validateGatewayRequest(req); err != nil {
		return nil, fmt.Errorf("게이트웨이 요청 유효성 오류: %w", err)
	}

	// 멀티 포인트 제보면 대표 좌표는 첫 점으로 저장하고, 전체 경로는 properties에 저장
	props := req.Properties
	if props == nil {
		props = map[string]interface{}{}
	}
	if len(req.PathCoords) > 0 {
		props["path_coords"] = req.PathCoords
		req.Lat = req.PathCoords[0].Lat
		req.Lng = req.PathCoords[0].Lng
	}

	gw := &Gateway{
		Lat:        req.Lat,
		Lng:        req.Lng,
		Type:       req.Type,
		Status:     "pending", // 항상 pending으로 시작
		Properties: props,
		ReportedBy: reporterID,
	}

	// 사용자(제보자) 당 “승인/반려 전(pending)” 제보 최대 5개 제한
	const pendingLimit = 5
	pendingCnt, err := s.repo.CountPendingGatewaysByReporter(ctx, reporterID)
	if err != nil {
		return nil, fmt.Errorf("대기 중 제보 수 조회 실패: %w", err)
	}
	if pendingCnt >= pendingLimit {
		return nil, &HTTPStatusError{
			Status:  http.StatusTooManyRequests,
			Message: fmt.Sprintf("대기 중 제보가 최대치(%d)입니다. 승인/반려 후에 다시 제보해주세요.", pendingLimit),
		}
	}

	created, err := s.repo.CreateGateway(ctx, gw)
	if err != nil {
		return nil, fmt.Errorf("게이트웨이 저장 실패: %w", err)
	}

	// 이벤트 로그 (reported)
	if err := s.repo.AddGatewayEvent(ctx, created.ID, "reported", reporterID, ""); err != nil {
		log.Printf("[spatial] gateway_events 기록 실패 (reported) | gateway_id=%s | err=%v", created.ID, err)
	}

	return created, nil
}

// validateGatewayRequest : 게이트웨이 제보 유효성 검사
func validateGatewayRequest(req CreateGatewayRequest) error {
	// 좌표 유효성 검사 (단일 or path)
	validateCoord := func(lat, lng float64) error {
		if lat < 33.0 || lat > 43.0 {
			return errors.New("위도가 대한민국 범위를 벗어났습니다 (33 ~ 43)")
		}
		if lng < 124.0 || lng > 132.0 {
			return errors.New("경도가 대한민국 범위를 벗어났습니다 (124 ~ 132)")
		}
		return nil
	}

	if len(req.PathCoords) > 0 {
		if len(req.PathCoords) < 2 {
			return errors.New("지름길 경로는 최소 2개의 점이 필요합니다")
		}
		for _, p := range req.PathCoords {
			if err := validateCoord(p.Lat, p.Lng); err != nil {
				return err
			}
		}
	} else {
		if err := validateCoord(req.Lat, req.Lng); err != nil {
			return err
		}
	}

	allowedTypes := map[string]bool{
		"shortcut":    true,
		"entrance":    true,
		"underground": true,
		"park_gate":   true,
	}
	if !allowedTypes[req.Type] {
		return fmt.Errorf(
			"허용되지 않는 게이트웨이 타입: %q (허용: shortcut|entrance|underground|park_gate)",
			req.Type,
		)
	}

	return nil
}

// ============================================================
// 7. ApproveGateway / RejectGateway : 관리자 상태 변경
// ============================================================

// GatewayStatusUpdateRequest : PATCH /gateways/:id/status 요청
type GatewayStatusUpdateRequest struct {
	Status string `json:"status"` // "approved" | "rejected"
	Reason string `json:"reason"` // 거부 사유 (선택)
}

// Admin: Graph edit requests
type GraphNodeCreateRequest struct {
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
	Type string  `json:"type"` // default: gateway
}

type GraphEdgeCreateRequest struct {
	FromID string `json:"from_id"`
	ToID   string `json:"to_id"`
}

type GraphNodeResponse struct {
	ID   string  `json:"id"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
	Type string  `json:"type"`
}

type GraphEdgeResponse struct {
	ID             string                 `json:"id"`
	FromID         string                 `json:"from_id"`
	ToID           string                 `json:"to_id"`
	DistanceMeters float64                `json:"distance_meters"`
	Features       navigation.EdgeFeatures `json:"features"`
}

// UpdateGatewayStatus : 관리자 권한으로 제보 상태 변경
//
// 허용 전이:
//
//	pending → approved : 네비게이션 엔진 그래프에 합류됨
//	pending → rejected : 반려
//	approved → rejected: 사후 취소
func (s *SpatialService) UpdateGatewayStatus(
	ctx context.Context,
	gatewayID string,
	req GatewayStatusUpdateRequest,
	adminID string,
) error {
	// 상태값 유효성 검사 (화이트리스트)
	allowedStatuses := map[string]bool{
		"approved": true,
		"rejected": true,
	}
	if !allowedStatuses[req.Status] {
		return fmt.Errorf(
			"허용되지 않는 상태값: %q (허용: approved|rejected)", req.Status,
		)
	}

	// 현재 상태 조회 (존재 여부 + 전이 유효성 확인)
	existing, err := s.repo.GetGatewayByID(ctx, gatewayID)
	if err != nil {
		return fmt.Errorf("게이트웨이 조회 실패: %w", err)
	}

	// 이미 같은 상태이면 불필요한 업데이트 방지
	if existing.Status == req.Status {
		return fmt.Errorf("이미 %q 상태입니다", req.Status)
	}

	if err := s.repo.UpdateGatewayStatus(ctx, gatewayID, req.Status, adminID); err != nil {
		return fmt.Errorf("게이트웨이 상태 업데이트 실패: %w", err)
	}

	// 이벤트 로그 (approved/rejected) + 사유 저장
	if err := s.repo.AddGatewayEvent(ctx, gatewayID, req.Status, adminID, req.Reason); err != nil {
		log.Printf("[spatial] gateway_events 기록 실패 (%s) | gateway_id=%s | err=%v", req.Status, gatewayID, err)
	}

	// 실제 그래프 반영:
	// - pending → approved : 노드/엣지를 생성/활성화하여 navigation/route에 포함
	// - approved → rejected: 생성했던 노드/엣지를 비활성화하여 경로 탐색에서 제외
	if req.Status == "approved" {
		if err := s.repo.ApplyGatewayGraph(ctx, existing, true); err != nil {
			return fmt.Errorf("게이트웨이 그래프 반영 실패: %w", err)
		}
	} else if req.Status == "rejected" && existing.Status == "approved" {
		if err := s.repo.ApplyGatewayGraph(ctx, existing, false); err != nil {
			return fmt.Errorf("게이트웨이 그래프 비활성화 실패: %w", err)
		}
	}

	return nil
}

// ============================================================
// Admin: Graph edit service
// ============================================================

func (s *SpatialService) CreateGraphNode(ctx context.Context, req GraphNodeCreateRequest) (*GraphNodeResponse, error) {
	if err := validateCoordinate(req.Lat, req.Lng); err != nil {
		return nil, err
	}
	t := strings.TrimSpace(req.Type)
	if t == "" {
		t = "gateway"
	}
	node, err := s.repo.CreateGraphNode(ctx, req.Lat, req.Lng, t)
	if err != nil {
		return nil, fmt.Errorf("노드 생성 실패: %w", err)
	}
	return &GraphNodeResponse{ID: node.ID, Lat: node.Lat, Lng: node.Lng, Type: node.Type}, nil
}

func (s *SpatialService) DeleteGraphNode(ctx context.Context, nodeID string) error {
	return s.repo.DeactivateGraphNode(ctx, nodeID)
}

func (s *SpatialService) CreateGraphEdge(ctx context.Context, req GraphEdgeCreateRequest) (*GraphEdgeResponse, error) {
	if strings.TrimSpace(req.FromID) == "" || strings.TrimSpace(req.ToID) == "" {
		return nil, errors.New("from_id/to_id가 필요합니다")
	}
	if req.FromID == req.ToID {
		return nil, errors.New("from_id와 to_id는 달라야 합니다")
	}
	edge, err := s.repo.CreateGraphEdge(ctx, req.FromID, req.ToID)
	if err != nil {
		return nil, fmt.Errorf("엣지 생성 실패: %w", err)
	}
	return &GraphEdgeResponse{
		ID: edge.ID, FromID: edge.FromID, ToID: edge.ToID, DistanceMeters: edge.Distance, Features: edge.Features,
	}, nil
}

func (s *SpatialService) DeleteGraphEdge(ctx context.Context, edgeID string) error {
	return s.repo.DeactivateGraphEdge(ctx, edgeID)
}

// ListGatewayEvents : 게이트웨이 이벤트 타임라인 조회 (관리자용)
func (s *SpatialService) ListGatewayEvents(ctx context.Context, gatewayID string) ([]*GatewayEvent, error) {
	if gatewayID == "" {
		return nil, errors.New("gateway_id가 비어있습니다")
	}
	events, err := s.repo.ListGatewayEvents(ctx, gatewayID)
	if err != nil {
		return nil, fmt.Errorf("게이트웨이 이벤트 조회 실패: %w", err)
	}
	return events, nil
}

// ListPendingGateways : 검토 대기 중인 제보 목록 조회 (관리자 전용)
func (s *SpatialService) ListPendingGateways(ctx context.Context) ([]*Gateway, error) {
	gws, err := s.repo.ListPendingGateways(ctx)
	if err != nil {
		return nil, fmt.Errorf("대기 중 게이트웨이 목록 조회 실패: %w", err)
	}
	return gws, nil
}

// ListGateways : 상태별/전체 제보 목록 조회 (관리자 전용)
// status: "pending"|"approved"|"rejected"|""(all)
func (s *SpatialService) ListGateways(ctx context.Context, status string) ([]*Gateway, error) {
	if status != "" {
		allowed := map[string]bool{"pending": true, "approved": true, "rejected": true}
		if !allowed[status] {
			return nil, fmt.Errorf("허용되지 않는 status: %q", status)
		}
	}
	gws, err := s.repo.ListGateways(ctx, status)
	if err != nil {
		return nil, fmt.Errorf("게이트웨이 목록 조회 실패: %w", err)
	}
	return gws, nil
}

// GetMyPendingGatewaysCount : 로그인 사용자 본인의 pending(대기) 제보 수 조회
func (s *SpatialService) GetMyPendingGatewaysCount(ctx context.Context, reporterID string) (int, error) {
	if reporterID == "" {
		return 0, errors.New("reporterID가 비어있습니다")
	}
	cnt, err := s.repo.CountPendingGatewaysByReporter(ctx, reporterID)
	if err != nil {
		return 0, fmt.Errorf("대기 중 제보 수 조회 실패: %w", err)
	}
	return cnt, nil
}

// ListMyGateways : 로그인 사용자 본인의 제보 목록 조회 (all/pending/approved/rejected)
func (s *SpatialService) ListMyGateways(ctx context.Context, reporterID string, status string) ([]*Gateway, error) {
	if reporterID == "" {
		return nil, errors.New("reporterID가 비어있습니다")
	}

	// status: ""(all) | pending | approved | rejected
	if status == "all" {
		status = ""
	}
	if status != "" {
		allowed := map[string]bool{"pending": true, "approved": true, "rejected": true}
		if !allowed[status] {
			return nil, fmt.Errorf("허용되지 않는 status: %q", status)
		}
	}

	gws, err := s.repo.ListGatewaysByReporter(ctx, reporterID, status)
	if err != nil {
		return nil, fmt.Errorf("내 제보 목록 조회 실패: %w", err)
	}
	return gws, nil
}

// ============================================================
// 8. SearchPlace : 네이버 지명 검색
// ============================================================

// PlaceSearchResponse : GET /search 응답
type PlaceSearchResponse struct {
	Query   string              `json:"query"`
	Results []NaverSearchResult `json:"results"`
	Count   int                 `json:"count"`
}

// SearchPlace : 네이버 Local Search API를 통해 장소 검색 및 좌표 반환
func (s *SpatialService) SearchPlace(
	ctx context.Context,
	query string,
) (*PlaceSearchResponse, error) {
	if s.naverClient == nil {
		return nil, errors.New(
			"네이버 검색 클라이언트가 초기화되지 않았습니다. 환경변수를 확인하세요",
		)
	}

	results, err := s.naverClient.Search(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("장소 검색 실패: %w", err)
	}

	// "이름(상호)" 중심으로 보이도록 title 매칭 결과를 우선 정렬.
	// Naver Local Search는 주소/지번/상호를 모두 검색하므로, 짧은 입력에서 주소 기반 결과가
	// 상위로 섞여 보일 수 있음 → title에 입력어가 포함된 항목을 먼저 보여줌.
	normQ := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(query), " ", ""))
	if normQ != "" && len(results) > 1 {
		type scored struct {
			r     NaverSearchResult
			score int
			pos   int // 매칭 위치 (작을수록 우선)
			idx   int
		}
		scoredList := make([]scored, 0, len(results))
		for i, r := range results {
			title := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(stripHTMLTags(r.Title)), " ", ""))
			addr := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(r.Address), " ", ""))
			road := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(r.RoadAddr), " ", ""))

			const noPos = 1 << 30
			score := 0
			pos := noPos

			// 1) 장소명(title) 매칭을 최우선 (정확일치/접두어 > 포함)
			if title != "" {
				if title == normQ {
					score = 5
					pos = 0
				} else if strings.HasPrefix(title, normQ) {
					score = 4
					pos = 0
				} else if p := strings.Index(title, normQ); p >= 0 {
					score = 3
					pos = p
				}
			}

			// 2) title 매칭이 없으면 주소/도로명 매칭을 사용하되, "매칭 위치"가 앞일수록 우선
			if score == 0 {
				bestPos := noPos
				if addr != "" {
					if p := strings.Index(addr, normQ); p >= 0 && p < bestPos {
						bestPos = p
					}
				}
				if road != "" {
					if p := strings.Index(road, normQ); p >= 0 && p < bestPos {
						bestPos = p
					}
				}
				if bestPos != noPos {
					score = 2
					pos = bestPos
				}
			}

			scoredList = append(scoredList, scored{r: r, score: score, pos: pos, idx: i})
		}

		sort.SliceStable(scoredList, func(i, j int) bool {
			if scoredList[i].score == scoredList[j].score {
				if scoredList[i].pos != scoredList[j].pos {
					return scoredList[i].pos < scoredList[j].pos
				}
				return scoredList[i].idx < scoredList[j].idx
			}
			return scoredList[i].score > scoredList[j].score
		})

		reordered := make([]NaverSearchResult, 0, len(results))
		for _, s := range scoredList {
			reordered = append(reordered, s.r)
		}
		results = reordered
	}

	// 최종 반환은 5개로 제한
	if len(results) > 5 {
		results = results[:5]
	}

	return &PlaceSearchResponse{
		Query:   query,
		Results: results,
		Count:   len(results),
	}, nil
}

// ============================================================
// 9. GetAreaGeometry : 공원/광장 공간 구조 조회
// ============================================================

// GetAreaGeometry : 공원 경계, 장애물(holes), 출입구 좌표 반환
func (s *SpatialService) GetAreaGeometry(
	ctx context.Context,
	areaID string,
) (*AreaGeometry, error) {
	if areaID == "" {
		return nil, errors.New("areaID가 비어있습니다")
	}

	geometry, err := s.repo.GetAreaGeometry(ctx, areaID)
	if err != nil {
		return nil, fmt.Errorf("공원 공간 데이터 조회 실패: %w", err)
	}

	return geometry, nil
}

// ============================================================
// 10. GetVisibilityGraph : 공원 내부 최적 가시 경로 계산
//     장애물이 없으면 직선, 있으면 장애물 윤곽 우회 경로 반환
// ============================================================

// VisibilityGraphRequest : GET /areas/:id/visibility-graph 쿼리 파라미터
type VisibilityGraphRequest struct {
	EntryLat float64
	EntryLng float64
	ExitLat  float64
	ExitLng  float64
}

// GetVisibilityGraph : 공원 진입점 → 진출점 최적 가시 경로 계산
//
// 알고리즘:
//  1. 공원 장애물 데이터 로드
//  2. 진입점 → 진출점 직선이 모든 장애물과 교차하지 않으면 직선 반환
//  3. 교차 시: 장애물 꼭짓점을 노드로, 가시성이 확보된 쌍을 엣지로
//     소규모 가시 그래프를 구성하여 다익스트라로 최단 경로 탐색
func (s *SpatialService) GetVisibilityGraph(
	ctx context.Context,
	areaID string,
	req VisibilityGraphRequest,
) (*VisibilityGraphResponse, error) {
	// 공원 공간 데이터 로드
	area, err := s.repo.GetAreaGeometry(ctx, areaID)
	if err != nil {
		return nil, fmt.Errorf("가시 그래프 계산을 위한 공원 데이터 로드 실패: %w", err)
	}

	entry := Coordinate{Lat: req.EntryLat, Lng: req.EntryLng}
	exit := Coordinate{Lat: req.ExitLat, Lng: req.ExitLng}

	// 직선 가시성 검사: 모든 장애물과 교차 여부 확인
	if isDirectVisible(entry, exit, area.Obstacles) {
		// 직선 경로 반환 (유클리드 거리)
		dist := euclidean2D(entry, exit)
		return &VisibilityGraphResponse{
			AreaID:         areaID,
			EntryID:        fmt.Sprintf("entry_%.6f_%.6f", req.EntryLat, req.EntryLng),
			ExitID:         fmt.Sprintf("exit_%.6f_%.6f", req.ExitLat, req.ExitLng),
			PathCoords:     []Coordinate{entry, exit},
			DistanceMeters: dist,
			IsDirectLine:   true,
		}, nil
	}

	// 장애물이 있을 경우: 가시 그래프 기반 우회 경로 계산
	path, dist := calcVisibilityPath(entry, exit, area.Obstacles)
	return &VisibilityGraphResponse{
		AreaID:         areaID,
		EntryID:        fmt.Sprintf("entry_%.6f_%.6f", req.EntryLat, req.EntryLng),
		ExitID:         fmt.Sprintf("exit_%.6f_%.6f", req.ExitLat, req.ExitLng),
		PathCoords:     path,
		DistanceMeters: dist,
		IsDirectLine:   false,
	}, nil
}

// ── 가시성 기하 연산 (math 패키지 활용) ───────────────────────────────

// euclidean2D : 두 좌표 사이의 유클리드 거리 (미터 근사)
func euclidean2D(a, b Coordinate) float64 {
	const latM = 111_320.0
	lngM := 111_320.0 * math.Cos(a.Lat*math.Pi/180.0)
	dY := (b.Lat - a.Lat) * latM
	dX := (b.Lng - a.Lng) * lngM
	return math.Sqrt(dX*dX + dY*dY)
}

// isDirectVisible : 두 점 사이의 직선이 어떤 장애물 폴리곤과도 교차하지 않으면 true
func isDirectVisible(a, b Coordinate, obstacles [][]Coordinate) bool {
	for _, obs := range obstacles {
		if segmentIntersectsPolygon(a, b, obs) {
			return false
		}
	}
	return true
}

// segmentIntersectsPolygon : 선분 AB가 폴리곤의 어떤 변과도 교차하면 true
func segmentIntersectsPolygon(a, b Coordinate, poly []Coordinate) bool {
	n := len(poly)
	for i := 0; i < n; i++ {
		c := poly[i]
		d := poly[(i+1)%n]
		if segmentsIntersect(a, b, c, d) {
			return true
		}
	}
	return false
}

// segmentsIntersect : 두 선분 (p1→p2)와 (p3→p4)의 교차 여부 판정
// 외적(Cross Product) 부호 기반 알고리즘
func segmentsIntersect(p1, p2, p3, p4 Coordinate) bool {
	cross := func(o, a, b Coordinate) float64 {
		return (a.Lng-o.Lng)*(b.Lat-o.Lat) - (a.Lat-o.Lat)*(b.Lng-o.Lng)
	}
	d1 := cross(p3, p4, p1)
	d2 := cross(p3, p4, p2)
	d3 := cross(p1, p2, p3)
	d4 := cross(p1, p2, p4)

	if ((d1 > 0 && d2 < 0) || (d1 < 0 && d2 > 0)) &&
		((d3 > 0 && d4 < 0) || (d3 < 0 && d4 > 0)) {
		return true
	}
	return false
}

// calcVisibilityPath : 장애물 꼭짓점을 활용한 가시 그래프 우회 경로 계산
// 모든 꼭짓점 + 출발/도착을 노드로 가시 그래프를 구성 후 최단 경로 탐색
func calcVisibilityPath(
	entry, exit Coordinate,
	obstacles [][]Coordinate,
) ([]Coordinate, float64) {
	// 모든 후보 노드 수집 (출발 + 도착 + 모든 장애물 꼭짓점)
	candidates := []Coordinate{entry, exit}
	for _, obs := range obstacles {
		candidates = append(candidates, obs...)
	}

	n := len(candidates)
	// 인접 비용 행렬 (가시성이 확보된 쌍만 연결)
	type edge struct {
		to   int
		cost float64
	}
	adjMatrix := make([][]edge, n)

	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if isDirectVisible(candidates[i], candidates[j], obstacles) {
				cost := euclidean2D(candidates[i], candidates[j])
				adjMatrix[i] = append(adjMatrix[i], edge{j, cost})
				adjMatrix[j] = append(adjMatrix[j], edge{i, cost})
			}
		}
	}

	// 소규모 다익스트라 (candidates 수가 적으므로 단순 구현)
	dist := make([]float64, n)
	prev := make([]int, n)
	for i := range dist {
		dist[i] = math.Inf(1)
		prev[i] = -1
	}
	dist[0] = 0 // 인덱스 0 = entry

	visited := make([]bool, n)
	for step := 0; step < n; step++ {
		// 미방문 중 최소 비용 노드 선택
		u := -1
		for i := 0; i < n; i++ {
			if !visited[i] && (u == -1 || dist[i] < dist[u]) {
				u = i
			}
		}
		if u == -1 || math.IsInf(dist[u], 1) {
			break
		}
		visited[u] = true

		for _, e := range adjMatrix[u] {
			if newCost := dist[u] + e.cost; newCost < dist[e.to] {
				dist[e.to] = newCost
				prev[e.to] = u
			}
		}
	}

	// 경로 역추적 (인덱스 1 = exit)
	if math.IsInf(dist[1], 1) {
		return []Coordinate{entry, exit}, euclidean2D(entry, exit)
	}

	// 경로 역추적 (인덱스 1 = exit)
	path := []Coordinate{}
	for cur := 1; cur != -1; cur = prev[cur] {
		path = append([]Coordinate{candidates[cur]}, path...)
	}

	return path, dist[1]
}
