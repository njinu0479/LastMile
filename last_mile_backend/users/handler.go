// users/handler.go
// Last Mile 프로젝트 — Users 도메인 API 엔드포인트
//
// 라우팅 구조:
//   POST   /api/v1/users/signup
//   POST   /api/v1/users/login
//   POST   /api/v1/users/refresh
//   GET    /api/v1/users/me               [AuthMiddleware]
//   PATCH  /api/v1/users/me/preferences  [AuthMiddleware]
//   DELETE /api/v1/users/me              [AuthMiddleware]
//
// 설계 원칙:
//   - Handler는 HTTP 관심사만 처리 (바인딩, 상태코드, 응답 포맷)
//   - 비즈니스 로직은 Service에 완전 위임
//   - 도메인 에러 → HTTP 상태코드 매핑은 mapError()에서 일원화

package users

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"last_mile_backend/core"
)

// ============================================================
// 1. Handler 구조체 및 생성자
// ============================================================

// UserHandler : Users 도메인 HTTP 핸들러
type UserHandler struct {
	svc UserService
}

// NewUserHandler : 의존성 주입 생성자
func NewUserHandler(svc UserService, jm *core.JWTManager) *UserHandler {
	return &UserHandler{svc: svc}
}

// ============================================================
// 2. 라우터 등록
// ============================================================

// RegisterRoutes : main.go에서 호출하여 라우트 등록
//
//	h := users.NewUserHandler(svc, jwtManager)
//	h.RegisterRoutes(router, jwtManager)
func (h *UserHandler) RegisterRoutes(r *gin.RouterGroup, jm *core.JWTManager) {
	users := r.Group("/users")
	{
		// 인증 불필요
		users.POST("/signup", h.SignUp)
		users.POST("/login", h.Login)
		users.POST("/refresh", h.Refresh)

		// 인증 필요
		auth := users.Group("", core.AuthMiddleware(jm))
		{
			auth.GET("/me", h.GetMe)
			auth.PATCH("/me/preferences", h.UpdatePreferences)
			auth.DELETE("/me", h.DeleteMe)
		}
	}
}

// ============================================================
// 3. POST /api/v1/users/signup
// ============================================================

// SignUp godoc
//
//	@Summary     회원가입
//	@Description 계정 생성 및 기본 가중치 설정 초기화. 성공 시 토큰 쌍 즉시 발급.
//	@Tags        users
//	@Accept      json
//	@Produce     json
//	@Param       body body SignUpRequest true "회원가입 요청"
//	@Success     201  {object} SignUpResponse
//	@Failure     400  {object} ErrorResponse
//	@Failure     409  {object} ErrorResponse "이메일 중복"
//	@Router      /api/v1/users/signup [post]
func (h *UserHandler) SignUp(ctx *gin.Context) {
	var req SignUpRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, errorResp(err.Error()))
		return
	}

	resp, err := h.svc.SignUp(ctx.Request.Context(), req)
	if err != nil {
		ctx.JSON(mapError(err), errorResp(err.Error()))
		return
	}

	ctx.JSON(http.StatusCreated, resp)
}

// ============================================================
// 4. POST /api/v1/users/login
// ============================================================

// Login godoc
//
//	@Summary     로그인
//	@Description 이메일/비밀번호 인증. Timing Attack 방어 적용.
//	@Tags        users
//	@Accept      json
//	@Produce     json
//	@Param       body body LoginRequest true "로그인 요청"
//	@Success     200  {object} core.TokenPair
//	@Failure     400  {object} ErrorResponse
//	@Failure     401  {object} ErrorResponse
//	@Router      /api/v1/users/login [post]
func (h *UserHandler) Login(ctx *gin.Context) {
	var req LoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, errorResp(err.Error()))
		return
	}

	tokens, err := h.svc.Login(ctx.Request.Context(), req)
	if err != nil {
		ctx.JSON(mapError(err), errorResp(err.Error()))
		return
	}

	ctx.JSON(http.StatusOK, tokens)
}

// ============================================================
// 5. POST /api/v1/users/refresh
// ============================================================

// refreshRequest : Refresh 요청 바디
type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// Refresh godoc
//
//	@Summary     토큰 갱신
//	@Description Token Rotation 적용. 기존 Refresh Token 즉시 무효화 후 새 쌍 발급.
//	@Tags        users
//	@Accept      json
//	@Produce     json
//	@Param       body body refreshRequest true "Refresh Token"
//	@Success     200  {object} core.TokenPair
//	@Failure     400  {object} ErrorResponse
//	@Failure     401  {object} ErrorResponse
//	@Router      /api/v1/users/refresh [post]
func (h *UserHandler) Refresh(ctx *gin.Context) {
	var req refreshRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, errorResp(err.Error()))
		return
	}

	tokens, err := h.svc.RefreshTokens(ctx.Request.Context(), req.RefreshToken)
	if err != nil {
		ctx.JSON(mapError(err), errorResp(err.Error()))
		return
	}

	ctx.JSON(http.StatusOK, tokens)
}

// ============================================================
// 6. GET /api/v1/users/me  [AuthRequired]
// ============================================================

// GetMe godoc
//
//	@Summary     내 프로필 조회
//	@Description 사용자 프로필 + 가중치 설정 반환.
//	@Tags        users
//	@Security    BearerAuth
//	@Produce     json
//	@Success     200 {object} UserProfileResponse
//	@Failure     401 {object} ErrorResponse
//	@Router      /api/v1/users/me [get]
func (h *UserHandler) GetMe(ctx *gin.Context) {
	claims, ok := core.GetClaims(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, errorResp("인증 정보가 없습니다"))
		return
	}

	profile, err := h.svc.GetMe(ctx.Request.Context(), claims.UserID)
	if err != nil {
		ctx.JSON(mapError(err), errorResp(err.Error()))
		return
	}

	ctx.JSON(http.StatusOK, profile)
}

// ============================================================
// 7. PATCH /api/v1/users/me/preferences  [AuthRequired]
// ============================================================

// UpdatePreferences godoc
//
//	@Summary     가중치 설정 수정
//	@Description 사용자의 회피/선호 강도(0~3) 부분 업데이트.
//	@Tags        users
//	@Security    BearerAuth
//	@Accept      json
//	@Produce     json
//	@Param       body body UpdatePreferencesRequest true "가중치 설정"
//	@Success     200  {object} UserPreferences
//	@Failure     400  {object} ErrorResponse
//	@Failure     401  {object} ErrorResponse
//	@Router      /api/v1/users/me/preferences [patch]
func (h *UserHandler) UpdatePreferences(ctx *gin.Context) {
	claims, ok := core.GetClaims(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, errorResp("인증 정보가 없습니다"))
		return
	}

	var req UpdatePreferencesRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, errorResp(err.Error()))
		return
	}

	prefs, err := h.svc.UpdatePreferences(ctx.Request.Context(), claims.UserID, req)
	if err != nil {
		ctx.JSON(mapError(err), errorResp(err.Error()))
		return
	}

	ctx.JSON(http.StatusOK, prefs)
}

// ============================================================
// 8. DELETE /api/v1/users/me  [AuthRequired]
// ============================================================

// DeleteMe godoc
//
//	@Summary     회원 탈퇴
//	@Description PII 즉시 익명화 + 모든 Refresh Token 파기. 복구 불가.
//	@Tags        users
//	@Security    BearerAuth
//	@Success     204 "No Content"
//	@Failure     401 {object} ErrorResponse
//	@Failure     404 {object} ErrorResponse
//	@Router      /api/v1/users/me [delete]
func (h *UserHandler) DeleteMe(ctx *gin.Context) {
	claims, ok := core.GetClaims(ctx)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, errorResp("인증 정보가 없습니다"))
		return
	}

	if err := h.svc.DeleteMe(ctx.Request.Context(), claims.UserID); err != nil {
		ctx.JSON(mapError(err), errorResp(err.Error()))
		return
	}

	ctx.Status(http.StatusNoContent) // 204: 바디 없음
}

// ============================================================
// 9. 공통 응답 포맷 및 에러 매핑
// ============================================================

// ErrorResponse : 에러 응답 공통 구조체
type ErrorResponse struct {
	Error string `json:"error"`
}

// errorResp : ErrorResponse 생성 헬퍼
func errorResp(msg string) ErrorResponse {
	return ErrorResponse{Error: msg}
}

// mapError : 도메인 에러 → HTTP 상태코드 매핑
//
// 새 도메인 에러 추가 시 여기에만 케이스 추가하면 됨
func mapError(err error) int {
	switch {
	case errors.Is(err, ErrEmailAlreadyExists):
		return http.StatusConflict // 409
	case errors.Is(err, ErrUserNotFound):
		return http.StatusNotFound // 404
	case errors.Is(err, ErrInvalidCredentials):
		return http.StatusUnauthorized // 401
	case errors.Is(err, ErrTokenInvalid),
		errors.Is(err, core.ErrTokenInvalid),
		errors.Is(err, core.ErrUnauthorized):
		return http.StatusUnauthorized // 401
	case errors.Is(err, core.ErrForbidden):
		return http.StatusForbidden // 403
	case errors.Is(err, ErrPreferencesNotFound):
		return http.StatusNotFound // 404
	default:
		// ErrPasswordTooWeak처럼 타입 단언이 필요한 경우
		var pwErr ErrPasswordTooWeak
		if errors.As(err, &pwErr) {
			return http.StatusBadRequest // 400
		}
		return http.StatusInternalServerError // 500
	}
}
