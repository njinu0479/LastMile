// etl/handler.go
// Last Mile 프로젝트 — ETL 도메인 HTTP 엔드포인트
//
// Python router.py의 Go 포팅:
//   PUT    /api/v1/internal/etl/safety-data/{region_code} → 안전 데이터 동기화
//   GET    /api/v1/internal/etl/logs                      → ETL 로그 조회
//   DELETE /api/v1/internal/etl/safety-data/outdated      → 만료 데이터 삭제
//   POST   /api/v1/spatial/gpx/upload                     → GPX 분석
//   POST   /api/v1/navigation/routes/{route_id}/feedback  → 경로 피드백

package etl

import (
	"io"
	"net/http"
	"strconv"

	"last_mile_backend/core"

	"github.com/gin-gonic/gin"
)

// ============================================================
// 1. ETLHandler 구조체 및 생성자
// ============================================================

// ETLHandler : ETL 도메인 HTTP 핸들러
type ETLHandler struct {
	svc *ETLService
}

// NewETLHandler : 의존성 주입 생성자
func NewETLHandler(svc *ETLService) *ETLHandler {
	return &ETLHandler{svc: svc}
}

// ============================================================
// 2. 라우터 등록
// ============================================================

// RegisterRoutes : ETL 관련 모든 라우트 등록
//
// main.go에서 호출:
//
//	etlHandler.RegisterRoutes(apiV1, jwtManager)
func (h *ETLHandler) RegisterRoutes(r *gin.RouterGroup, jm *core.JWTManager) {
	// 관리자 전용 — AuthMiddleware + AdminMiddleware 체이닝
	internal := r.Group("/internal/etl", core.AuthMiddleware(jm), core.AdminMiddleware())
	{
		internal.PUT("/safety-data/:region_code", h.UpsertSafetyData)
		internal.GET("/logs", h.GetEtlLogs)
		internal.DELETE("/safety-data/outdated", h.DeleteOutdated)
		internal.POST("/run", h.TriggerETL)
	}

	// 인증 필요 (일반 유저)
	auth := r.Group("", core.AuthMiddleware(jm))
	{
		auth.POST("/spatial/gpx/upload", h.UploadGPX)
		auth.POST("/navigation/routes/:route_id/feedback", h.SubmitFeedback)
	}
}

// ============================================================
// 3. PUT /api/v1/internal/etl/safety-data/{region_code}
// ============================================================

// UpsertSafetyData godoc
//
//	@Summary     안전 데이터 동기화
//	@Description 공공데이터 안전 시설물 데이터를 Upsert 방식으로 DB 동기화
//	@Tags        etl-internal
//	@Produce     json
//	@Param       region_code        path   string true  "지역 코드 (예: seoul)"
//	@Param       stairs_geojson     query  string false "계단 GeoJSON 파일 경로"
//	@Param       streetlight_csv    query  string false "가로등 CSV 파일 경로"
//	@Param       security_light_csv query  string false "보안등 CSV 파일 경로"
//	@Param       slope_json         query  string false "경사도 JSON 파일 경로"
//	@Success     200 {object} SafetyDataSyncResponse
//	@Failure     500 {object} map[string]string
//	@Router      /internal/etl/safety-data/{region_code} [put]
func (h *ETLHandler) UpsertSafetyData(c *gin.Context) {
	regionCode := c.Param("region_code")

	cfg := SyncConfig{
		RegionCode:       regionCode,
		StairsGeoJSON:    c.Query("stairs_geojson"),
		StreetlightCSV:   c.Query("streetlight_csv"),
		SecurityLightCSV: c.Query("security_light_csv"),
		SlopeJSON:        c.Query("slope_json"),
	}

	resp, err := h.svc.SyncSafetyData(c.Request.Context(), cfg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================
// 4. GET /api/v1/internal/etl/logs
// ============================================================

// GetEtlLogs godoc
//
//	@Summary     ETL 로그 조회
//	@Description 배치 작업 성공/실패 및 데이터 업데이트 로그 확인
//	@Tags        etl-internal
//	@Produce     json
//	@Success     200 {object} EtlLogsResponse
//	@Failure     500 {object} map[string]string
//	@Router      /internal/etl/logs [get]
func (h *ETLHandler) GetEtlLogs(c *gin.Context) {
	resp, err := h.svc.GetEtlLogs(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================
// 5. DELETE /api/v1/internal/etl/safety-data/outdated
// ============================================================

// DeleteOutdated godoc
//
//	@Summary     만료 데이터 삭제
//	@Description N일 이상 된 안전 데이터 파기
//	@Tags        etl-internal
//	@Produce     json
//	@Param       days query int false "기준 일수 (기본값: 180, 최소: 30)"
//	@Success     200 {object} DeleteOutdatedResponse
//	@Failure     500 {object} map[string]string
//	@Router      /internal/etl/safety-data/outdated [delete]
func (h *ETLHandler) DeleteOutdated(c *gin.Context) {
	days := 180
	if d := c.Query("days"); d != "" {
		if parsed, err := strconv.Atoi(d); err == nil && parsed >= 30 {
			days = parsed
		}
	}

	resp, err := h.svc.DeleteOutdatedSafetyData(c.Request.Context(), days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================
// 6. POST /api/v1/spatial/gpx/upload
// ============================================================

// UploadGPX godoc
//
//	@Summary     GPX 데이터 업로드
//	@Description 실제 보행 GPX 데이터를 분석하여 지도에 없는 새로운 길 후보지 추출
//	@Tags        etl-gpx
//	@Accept      multipart/form-data
//	@Produce     json
//	@Param       file formData file true ".gpx 파일"
//	@Success     200 {object} GPXUploadResponse
//	@Failure     400 {object} map[string]string
//	@Failure     500 {object} map[string]string
//	@Router      /spatial/gpx/upload [post]
func (h *ETLHandler) UploadGPX(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "파일 업로드 실패: " + err.Error()})
		return
	}
	defer file.Close()

	// .gpx 확장자 검증
	if len(header.Filename) < 4 ||
		header.Filename[len(header.Filename)-4:] != ".gpx" {
		c.JSON(http.StatusBadRequest, gin.H{"error": ".gpx 파일만 업로드 가능합니다"})
		return
	}

	// 파일 크기 제한 (10MB)
	const maxSize = 10 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxSize))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "파일 읽기 실패"})
		return
	}

	resp, err := h.svc.AnalyzeGPX(c.Request.Context(), data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================
// 7. POST /api/v1/navigation/routes/{route_id}/feedback
// ============================================================

// SubmitFeedback godoc
//
//	@Summary     경로 피드백 제출
//	@Description 사용자의 경로 만족도 피드백을 수집하여 가중치 보정 트리거
//	@Tags        etl-feedback
//	@Accept      json
//	@Produce     json
//	@Param       route_id path   string               true "Route ID"
//	@Param       body     body   RouteFeedbackRequest true "피드백 데이터"
//	@Success     200 {object} RouteFeedbackResponse
//	@Failure     400 {object} map[string]string
//	@Failure     500 {object} map[string]string
//	@Router      /navigation/routes/{route_id}/feedback [post]
func (h *ETLHandler) SubmitFeedback(c *gin.Context) {
	routeID := c.Param("route_id")
	if routeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "route_id가 필요합니다"})
		return
	}

	var req RouteFeedbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "요청 형식 오류: " + err.Error()})
		return
	}

	resp, err := h.svc.ApplyRouteFeedback(c.Request.Context(), routeID, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================
// 8. POST /api/v1/internal/etl/run — 수동 트리거
// ============================================================

// TriggerETL godoc
//
//	@Summary     ETL 수동 실행
//	@Description Mock 수집기로 ETL 프로세스 즉시 실행 (테스트/관리자용)
//	@Tags        etl-internal
//	@Produce     json
//	@Success     200 {object} map[string]string
//	@Failure     500 {object} map[string]string
//	@Router      /internal/etl/run [post]
func (h *ETLHandler) TriggerETL(c *gin.Context) {
	if err := h.svc.RunSafetyUpdate(c.Request.Context()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "ETL 프로세스가 성공적으로 완료되었습니다"})
}
