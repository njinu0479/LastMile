// navigation/handler.go
// Last Mile 프로젝트 - Navigation HTTP 엔드포인트 (Gin 기반)

package navigation

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ============================================================
// 1. NavigationHandler 구조체 및 생성자
// ============================================================

type NavigationHandler struct {
	service *NavigationService
}

func NewNavigationHandler(service *NavigationService) *NavigationHandler {
	return &NavigationHandler{service: service}
}

// ============================================================
// 2. 라우터 등록
// ============================================================

func (h *NavigationHandler) RegisterRoutes(r *gin.RouterGroup) {
	nav := r.Group("/navigation")
	{
		nav.POST("/route", h.HandleRoute)
		nav.GET("/detour-index", h.HandleDetourIndex)
		nav.GET("/edges/:edge_id/safety-score", h.HandleEdgeSafetyScore)
	}
}

// ============================================================
// 3. POST /api/v1/navigation/route
// ============================================================

// HandleRoute godoc
//
//	@Summary     경로 탐색
//	@Description 출발지/도착지 기반 3종 경로 반환 (최단/균형/안심)
//	@Tags        navigation
//	@Accept      json
//	@Produce     json
//	@Param       body body RouteRequest true "경로 요청"
//	@Success     200 {object} RouteResponse
//	@Failure     400 {object} map[string]string
//	@Failure     500 {object} map[string]string
//	@Router      /navigation/route [post]
func (h *NavigationHandler) HandleRoute(c *gin.Context) {
	var req RouteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "요청 형식이 올바르지 않습니다: " + sanitizeError(err)})
		return
	}

	result, err := h.service.GetRoutes(c.Request.Context(), req)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	log.Printf("[nav] 경로 탐색 완료 | origin:(%.4f,%.4f) → dest:(%.4f,%.4f)",
		req.Origin.Lat, req.Origin.Lng,
		req.Destination.Lat, req.Destination.Lng,
	)

	c.JSON(http.StatusOK, result)
}

// ============================================================
// 4. GET /api/v1/navigation/detour-index
// ============================================================

// HandleDetourIndex godoc
//
//	@Summary     우회율 조회
//	@Description 추천 경로의 직선 거리 대비 우회율 분석
//	@Tags        navigation
//	@Produce     json
//	@Param       origin_lat query number true  "출발지 위도"
//	@Param       origin_lng query number true  "출발지 경도"
//	@Param       dest_lat   query number true  "도착지 위도"
//	@Param       dest_lng   query number true  "도착지 경도"
//	@Param       type       query string false "경로 유형 (shortest|balanced|safe)"
//	@Success     200 {object} map[string]interface{}
//	@Failure     400 {object} map[string]string
//	@Router      /navigation/detour-index [get]
func (h *NavigationHandler) HandleDetourIndex(c *gin.Context) {
	originLat, err := parseQueryFloat(c, "origin_lat")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	originLng, err := parseQueryFloat(c, "origin_lng")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	destLat, err := parseQueryFloat(c, "dest_lat")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	destLng, err := parseQueryFloat(c, "dest_lng")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	weightType := c.DefaultQuery("type", "balanced")

	routeReq := RouteRequest{
		Origin:      Coordinate{Lat: originLat, Lng: originLng},
		Destination: Coordinate{Lat: destLat, Lng: destLng},
	}

	bundle, err := h.service.GetRoutes(c.Request.Context(), routeReq)
	if err != nil {
		c.JSON(classifyError(err), gin.H{"error": err.Error()})
		return
	}

	var detail *RouteDetail
	switch strings.ToLower(weightType) {
	case "shortest":
		detail = bundle.Shortest
	case "safe":
		detail = bundle.Safe
	default:
		detail = bundle.Balanced
	}

	c.JSON(http.StatusOK, gin.H{
		"route_type":   weightType,
		"detour_index": detail.DetourIndex,
		"explanation":  formatDetourExplanation(detail.DetourIndex),
	})
}

// ============================================================
// 5. GET /api/v1/navigation/edges/:edge_id/safety-score
// ============================================================

// HandleEdgeSafetyScore godoc
//
//	@Summary     간선 안전 점수 조회
//	@Description 특정 도로(Edge)의 조명/CCTV 기반 안전 점수 반환
//	@Tags        navigation
//	@Produce     json
//	@Param       edge_id path string true "Edge ID"
//	@Success     200 {object} map[string]interface{}
//	@Failure     400 {object} map[string]string
//	@Router      /navigation/edges/{edge_id}/safety-score [get]
func (h *NavigationHandler) HandleEdgeSafetyScore(c *gin.Context) {
	edgeID := c.Param("edge_id")
	if edgeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "edge_id가 필요합니다"})
		return
	}

	score := calcFakeSafetyScore(edgeID)

	c.JSON(http.StatusOK, gin.H{
		"edge_id":       edgeID,
		"safety_score":  score.total,
		"light_density": score.light,
		"cctv_density":  score.cctv,
		"grade":         score.grade,
	})
}

// ============================================================
// 6. 유틸리티
// ============================================================

// parseQueryFloat : Gin 컨텍스트에서 float64 쿼리 파라미터 파싱
func parseQueryFloat(c *gin.Context, key string) (float64, error) {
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

// formatDetourExplanation : 우회율을 사람이 읽기 쉬운 문자열로 변환
func formatDetourExplanation(detourIndex float64) string {
	return fmt.Sprintf("직선 거리 대비 %.0f%% 우회", (detourIndex-1.0)*100)
}

// classifyError : 에러 → HTTP 상태코드 분류 (sentinel error 기반)
func classifyError(err error) int {
	msg := err.Error()
	switch {
	// 데이터/지원 범위 문제는 404로 분류 (클라이언트에서 "입력/형식 오류"로 오해하지 않도록)
	case strings.Contains(msg, "데이터가 없습니다") ||
		strings.Contains(msg, "지원 범위"):
		return http.StatusNotFound
	case strings.Contains(msg, "유효성 검사") ||
		strings.Contains(msg, "형식") ||
		strings.Contains(msg, "동일") ||
		strings.Contains(msg, "범위"):
		return http.StatusBadRequest
	case strings.Contains(msg, "없습니다"):
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

// sanitizeError : 내부 에러 메시지에서 민감 정보 제거
func sanitizeError(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "unknown field") {
		return "허용되지 않는 필드가 포함되어 있습니다"
	}
	if strings.Contains(msg, "cannot unmarshal") {
		return "데이터 타입이 올바르지 않습니다"
	}
	return msg
}

// fakeSafetyScore : 임시 안전 점수
type fakeSafetyScore struct {
	total float64
	light float64
	cctv  float64
	grade string
}

// calcFakeSafetyScore : 가짜 그래프 기반 안전 점수 계산
func calcFakeSafetyScore(edgeID string) fakeSafetyScore {
	g := loadFakeGraphContext()
	for _, edges := range g.AdjList {
		for _, e := range edges {
			if e.ID == edgeID {
				total := (e.Features.LightDensity + e.Features.CCTVDensity) / 2.0
				grade := "D"
				switch {
				case total >= 0.8:
					grade = "A"
				case total >= 0.6:
					grade = "B"
				case total >= 0.4:
					grade = "C"
				}
				return fakeSafetyScore{
					total: total,
					light: e.Features.LightDensity,
					cctv:  e.Features.CCTVDensity,
					grade: grade,
				}
			}
		}
	}
	return fakeSafetyScore{total: 0, light: 0, cctv: 0, grade: "D"}
}
