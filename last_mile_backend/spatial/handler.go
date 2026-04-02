// spatial/handler.go
// Last Mile 프로젝트 — Spatial 도메인 HTTP 엔드포인트 (Gin 기반)

package spatial

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"last_mile_backend/core"
)

// ============================================================
// 1. SpatialHandler 구조체 및 생성자
// ============================================================

type SpatialHandler struct {
	service *SpatialService
}

func NewSpatialHandler(service *SpatialService) *SpatialHandler {
	return &SpatialHandler{service: service}
}

// ============================================================
// 2. 라우터 등록
// ============================================================

func (h *SpatialHandler) RegisterRoutes(r *gin.RouterGroup, jm *core.JWTManager) {
	sp := r.Group("/spatial")
	{
		// 인증 불필요
		sp.GET("/graph-context", h.HandleGraphContext)
		sp.GET("/search", h.HandleSearch)
		sp.GET("/areas/:area_id/geometry", h.HandleAreaGeometry)
		sp.GET("/areas/:area_id/visibility-graph", h.HandleVisibilityGraph)

		// 인증 필요 (일반 유저)
		auth := sp.Group("", core.AuthMiddleware(jm))
		{
			auth.POST("/gateways", h.HandleCreateGateway)
			auth.GET("/gateways/me/pending_count", h.HandleMyPendingGatewaysCount)
			auth.GET("/gateways/me", h.HandleListMyGateways)
		}

		// 관리자 전용
		admin := sp.Group("", core.AuthMiddleware(jm), core.AdminMiddleware())
		{
			admin.GET("/gateways/pending", h.HandleListPendingGateways)
			admin.GET("/gateways", h.HandleListGateways)
			admin.PATCH("/gateways/:gateway_id/status", h.HandleUpdateGatewayStatus)
			admin.GET("/gateways/:gateway_id/events", h.HandleListGatewayEvents)
			admin.GET("/safety-map", h.HandleAdminSafetyMap)

			// 그래프 편집(관리자): 노드/엣지 생성 및 비활성화(삭제)
			admin.POST("/graph/nodes", h.HandleCreateGraphNode)
			admin.DELETE("/graph/nodes/:node_id", h.HandleDeleteGraphNode)
			admin.POST("/graph/edges", h.HandleCreateGraphEdge)
			admin.DELETE("/graph/edges/:edge_id", h.HandleDeleteGraphEdge)
		}
	}
}

// ============================================================
// Admin: Graph edit endpoints
// ============================================================

func (h *SpatialHandler) HandleCreateGraphNode(c *gin.Context) {
	var req GraphNodeCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "요청 형식 오류: " + err.Error()})
		return
	}

	node, err := h.service.CreateGraphNode(c.Request.Context(), req)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, node)
}

func (h *SpatialHandler) HandleDeleteGraphNode(c *gin.Context) {
	id := c.Param("node_id")
	if strings.TrimSpace(id) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "node_id가 필요합니다"})
		return
	}
	if err := h.service.DeleteGraphNode(c.Request.Context(), id); err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"node_id": id, "status": "deleted"})
}

func (h *SpatialHandler) HandleCreateGraphEdge(c *gin.Context) {
	var req GraphEdgeCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "요청 형식 오류: " + err.Error()})
		return
	}
	edge, err := h.service.CreateGraphEdge(c.Request.Context(), req)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, edge)
}

func (h *SpatialHandler) HandleDeleteGraphEdge(c *gin.Context) {
	id := c.Param("edge_id")
	if strings.TrimSpace(id) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "edge_id가 필요합니다"})
		return
	}
	if err := h.service.DeleteGraphEdge(c.Request.Context(), id); err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"edge_id": id, "status": "deleted"})
}

// ============================================================
// 3. GET /api/v1/spatial/graph-context
// ============================================================

// HandleGraphContext godoc
//
//	@Summary     그래프 데이터 조회
//	@Description BBox 내 노드/엣지 그래프 데이터 반환
//	@Tags        spatial
//	@Produce     json
//	@Param       min_lat query number true "최소 위도"
//	@Param       min_lng query number true "최소 경도"
//	@Param       max_lat query number true "최대 위도"
//	@Param       max_lng query number true "최대 경도"
//	@Success     200 {object} GraphContextResponse
//	@Failure     400 {object} map[string]string
//	@Router      /spatial/graph-context [get]
func (h *SpatialHandler) HandleGraphContext(c *gin.Context) {
	minLat, err := parseFloat(c, "min_lat")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	minLng, err := parseFloat(c, "min_lng")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	maxLat, err := parseFloat(c, "max_lat")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	maxLng, err := parseFloat(c, "max_lng")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	result, err := h.service.GetGraphContext(c.Request.Context(), minLat, minLng, maxLat, maxLng)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	log.Printf("[spatial] graph-context | 노드:%d 엣지:%d | BBox(%.4f,%.4f,%.4f,%.4f)",
		result.NodeCount, result.EdgeCount, minLat, minLng, maxLat, maxLng)

	c.JSON(http.StatusOK, result)
}

// ============================================================
// 4. POST /api/v1/spatial/gateways
// ============================================================

// HandleCreateGateway godoc
//
//	@Summary     지름길 제보 등록
//	@Description 새로운 쪽문/출입구 위치 제보 (인증 필요)
//	@Tags        spatial
//	@Security    BearerAuth
//	@Accept      json
//	@Produce     json
//	@Param       body body CreateGatewayRequest true "제보 데이터"
//	@Success     201 {object} Gateway
//	@Failure     400 {object} map[string]string
//	@Failure     401 {object} map[string]string
//	@Router      /spatial/gateways [post]
func (h *SpatialHandler) HandleCreateGateway(c *gin.Context) {
	// JWT 미들웨어에서 추출한 사용자 ID 사용
	claims, ok := core.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "인증 정보가 없습니다"})
		return
	}

	var req CreateGatewayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[spatial] 게이트웨이 제보 바디 파싱 실패 | 사용자:%s | err=%v", claims.UserID, err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "요청 형식 오류: " + err.Error()})
		return
	}

	gw, err := h.service.CreateGateway(c.Request.Context(), req, claims.UserID)
	if err != nil {
		log.Printf("[spatial] 게이트웨이 제보 처리 실패 | 사용자:%s | err=%v", claims.UserID, err)
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	log.Printf("[spatial] 게이트웨이 제보 등록 | ID:%s | 타입:%s | 위치:(%.4f,%.4f) | 제보자:%s",
		gw.ID, gw.Type, gw.Lat, gw.Lng, claims.UserID)

	c.JSON(http.StatusCreated, gw)
}

// ============================================================
// 5. GET /api/v1/spatial/gateways/me/pending_count  [User]
// ============================================================

func (h *SpatialHandler) HandleMyPendingGatewaysCount(c *gin.Context) {
	claims, ok := core.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "인증 정보가 없습니다"})
		return
	}

	cnt, err := h.service.GetMyPendingGatewaysCount(c.Request.Context(), claims.UserID)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"pending_count": cnt})
}

// ============================================================
// 6. GET /api/v1/spatial/gateways/me?status=...  [User]
// ============================================================

func (h *SpatialHandler) HandleListMyGateways(c *gin.Context) {
	claims, ok := core.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "인증 정보가 없습니다"})
		return
	}

	status := strings.TrimSpace(c.Query("status"))
	if status == "" {
		status = "all"
	}

	gws, err := h.service.ListMyGateways(c.Request.Context(), claims.UserID, status)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"count":    len(gws),
		"gateways": gws,
	})
}

// ============================================================
// 5. GET /api/v1/spatial/gateways/pending  [Admin]
// ============================================================

// HandleListPendingGateways godoc
//
//	@Summary     대기 중 제보 목록 (관리자)
//	@Description 승인 대기 중인 지름길 제보 목록 조회
//	@Tags        spatial
//	@Security    BearerAuth
//	@Produce     json
//	@Success     200 {object} map[string]interface{}
//	@Failure     401 {object} map[string]string
//	@Failure     403 {object} map[string]string
//	@Router      /spatial/gateways/pending [get]
func (h *SpatialHandler) HandleListPendingGateways(c *gin.Context) {
	gws, err := h.service.ListPendingGateways(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"pending_count": len(gws),
		"gateways":      gws,
	})
}

// ============================================================
// 6. GET /api/v1/spatial/gateways?status=...  [Admin]
// ============================================================

func (h *SpatialHandler) HandleListGateways(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	if status == "all" {
		status = ""
	}

	gws, err := h.service.ListGateways(c.Request.Context(), status)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"count":    len(gws),
		"gateways": gws,
	})
}

// ============================================================
// 6. PATCH /api/v1/spatial/gateways/:gateway_id/status  [Admin]
// ============================================================

// HandleUpdateGatewayStatus godoc
//
//	@Summary     제보 상태 변경 (관리자)
//	@Description 대기 중인 지름길 제보 승인/거절
//	@Tags        spatial
//	@Security    BearerAuth
//	@Accept      json
//	@Produce     json
//	@Param       gateway_id path   string                     true "Gateway ID"
//	@Param       body       body   GatewayStatusUpdateRequest true "상태 변경 요청"
//	@Success     200 {object} map[string]string
//	@Failure     400 {object} map[string]string
//	@Failure     401 {object} map[string]string
//	@Failure     403 {object} map[string]string
//	@Router      /spatial/gateways/{gateway_id}/status [patch]
func (h *SpatialHandler) HandleUpdateGatewayStatus(c *gin.Context) {
	gatewayID := c.Param("gateway_id")
	if gatewayID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "gateway_id가 필요합니다"})
		return
	}

	claims, ok := core.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "인증 정보가 없습니다"})
		return
	}

	var req GatewayStatusUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "요청 형식 오류: " + err.Error()})
		return
	}

	if err := h.service.UpdateGatewayStatus(c.Request.Context(), gatewayID, req, claims.UserID); err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	log.Printf("[spatial] 게이트웨이 상태 변경 | ID:%s | 상태:%s | 관리자:%s",
		gatewayID, req.Status, claims.UserID)

	c.JSON(http.StatusOK, gin.H{
		"gateway_id": gatewayID,
		"new_status": req.Status,
		"message":    fmt.Sprintf("게이트웨이가 '%s' 상태로 변경되었습니다", req.Status),
	})
}

// ============================================================
// 7. GET /api/v1/spatial/gateways/:gateway_id/events  [Admin]
// ============================================================

func (h *SpatialHandler) HandleListGatewayEvents(c *gin.Context) {
	gatewayID := c.Param("gateway_id")
	if gatewayID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "gateway_id가 필요합니다"})
		return
	}

	events, err := h.service.ListGatewayEvents(c.Request.Context(), gatewayID)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"events": events})
}

// ============================================================
// 7. GET /api/v1/spatial/search
// ============================================================

// HandleSearch godoc
//
//	@Summary     장소 검색
//	@Description 네이버 Local Search API를 통한 장소 검색
//	@Tags        spatial
//	@Produce     json
//	@Param       query query string true "검색어"
//	@Success     200 {object} PlaceSearchResponse
//	@Failure     400 {object} map[string]string
//	@Failure     500 {object} map[string]string
//	@Router      /spatial/search [get]
func (h *SpatialHandler) HandleSearch(c *gin.Context) {
	query := strings.TrimSpace(c.Query("query"))
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query 파라미터가 필요합니다"})
		return
	}
	if len([]rune(query)) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "검색어는 100자 이내로 입력해주세요"})
		return
	}

	result, err := h.service.SearchPlace(c.Request.Context(), query)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	log.Printf("[spatial] 장소 검색 | query:%q | 결과:%d건", query, result.Count)

	c.JSON(http.StatusOK, result)
}

// ============================================================
// 8. GET /api/v1/spatial/areas/:area_id/geometry
// ============================================================

// HandleAreaGeometry godoc
//
//	@Summary     공원 공간 데이터 조회
//	@Description 공원 경계/장애물/출입구 geometry 반환
//	@Tags        spatial
//	@Produce     json
//	@Param       area_id path string true "Area ID"
//	@Success     200 {object} AreaGeometry
//	@Failure     400 {object} map[string]string
//	@Router      /spatial/areas/{area_id}/geometry [get]
func (h *SpatialHandler) HandleAreaGeometry(c *gin.Context) {
	areaID := c.Param("area_id")
	if areaID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "area_id가 필요합니다"})
		return
	}

	geometry, err := h.service.GetAreaGeometry(c.Request.Context(), areaID)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, geometry)
}

// ============================================================
// 9. GET /api/v1/spatial/areas/:area_id/visibility-graph
// ============================================================

// HandleVisibilityGraph godoc
//
//	@Summary     공원 내 가시 경로 계산
//	@Description 공원 진입점 → 진출점 최적 가시 경로 반환
//	@Tags        spatial
//	@Produce     json
//	@Param       area_id   path   string true  "Area ID"
//	@Param       entry_lat query  number true  "진입 위도"
//	@Param       entry_lng query  number true  "진입 경도"
//	@Param       exit_lat  query  number true  "진출 위도"
//	@Param       exit_lng  query  number true  "진출 경도"
//	@Success     200 {object} VisibilityGraphResponse
//	@Failure     400 {object} map[string]string
//	@Router      /spatial/areas/{area_id}/visibility-graph [get]
func (h *SpatialHandler) HandleVisibilityGraph(c *gin.Context) {
	areaID := c.Param("area_id")
	if areaID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "area_id가 필요합니다"})
		return
	}

	entryLat, err := parseFloat(c, "entry_lat")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	entryLng, err := parseFloat(c, "entry_lng")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	exitLat, err := parseFloat(c, "exit_lat")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	exitLng, err := parseFloat(c, "exit_lng")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req := VisibilityGraphRequest{
		EntryLat: entryLat, EntryLng: entryLng,
		ExitLat: exitLat, ExitLng: exitLng,
	}

	result, err := h.service.GetVisibilityGraph(c.Request.Context(), areaID, req)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	log.Printf("[spatial] 가시 그래프 계산 | area:%s | 직선:%v | 거리:%.1fm",
		areaID, result.IsDirectLine, result.DistanceMeters)

	c.JSON(http.StatusOK, result)
}

// ============================================================
// 9-1. GET /api/v1/spatial/safety-map  [Admin]
// ============================================================

// HandleAdminSafetyMap : DB 반영 CCTV·가로등(security_lights)·계단 간선·경사 간선·경사 샘플 (BBox JSON, Leaflet/OSM 등과 연동)
func (h *SpatialHandler) HandleAdminSafetyMap(c *gin.Context) {
	const (
		defMinLat = 37.42
		defMinLng = 126.76
		defMaxLat = 37.70
		defMaxLng = 127.22
	)

	minLat, err := parseQueryFloatWithDefault(c, "min_lat", defMinLat)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	minLng, err := parseQueryFloatWithDefault(c, "min_lng", defMinLng)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	maxLat, err := parseQueryFloatWithDefault(c, "max_lat", defMaxLat)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	maxLng, err := parseQueryFloatWithDefault(c, "max_lng", defMaxLng)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if minLat >= maxLat || minLng >= maxLng {
		c.JSON(http.StatusBadRequest, gin.H{"error": "min_lat < max_lat, min_lng < max_lng 이어야 합니다"})
		return
	}

	const defLimit = 15000
	const maxLimit = 50000
	limit := defLimit
	if v := strings.TrimSpace(c.Query("limit")); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit은 1 이상 정수"})
			return
		}
		limit = n
		if limit > maxLimit {
			limit = maxLimit
		}
	}

	result, err := h.service.GetAdminSafetyMap(c.Request.Context(), minLat, minLng, maxLat, maxLng, limit)
	if err != nil {
		log.Printf("[spatial] admin safety-map: %v", err)
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

// ============================================================
// 10. 공통 유틸리티
// ============================================================

func parseQueryFloatWithDefault(c *gin.Context, key string, def float64) (float64, error) {
	v := strings.TrimSpace(c.Query(key))
	if v == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("파라미터 %q의 값 %q이 숫자가 아닙니다", key, v)
	}
	return f, nil
}

// parseFloat : Gin 컨텍스트에서 float64 쿼리 파라미터 파싱
func parseFloat(c *gin.Context, key string) (float64, error) {
	v := c.Query(key)
	if v == "" {
		return 0, fmt.Errorf("필수 파라미터 누락: %q", key)
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("파라미터 %q의 값 %q이 숫자가 아닙니다", key, v)
	}
	return f, nil
}

// classifyError : 에러 메시지 기반 HTTP 상태코드 분류
func classifyError(err error) int {
	// 서비스 계층에서 명시적으로 상태코드를 넘기는 경우 우선 적용
	type statusCoder interface {
		StatusCode() int
	}
	if sc, ok := err.(statusCoder); ok {
		return sc.StatusCode()
	}

	msg := err.Error()
	switch {
	case strings.Contains(msg, "유효성") ||
		strings.Contains(msg, "허용되지") ||
		strings.Contains(msg, "비어있") ||
		strings.Contains(msg, "범위"):
		return http.StatusBadRequest
	case strings.Contains(msg, "찾을 수 없"):
		return http.StatusNotFound
	case strings.Contains(msg, "네이버 API"):
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
