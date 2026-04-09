// core/middleware.go
// Last Mile 프로젝트 — Gin 인증/권한 미들웨어
//
// 설계 원칙:
//   - AuthMiddleware : Bearer 토큰 검증 → ctx에 JWTClaims 주입
//   - AdminMiddleware: role == "admin" 검증 (AuthMiddleware 이후 체이닝)
//   - 핸들러는 ctx.MustGet(CtxClaimsKey)로 Claims 꺼내어 사용

package core

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// CtxClaimsKey : Gin context에 JWTClaims를 저장할 키
const CtxClaimsKey = "jwt_claims"

// ============================================================
// 1. 인증 미들웨어 (JWT Bearer 검증)
// ============================================================

// AuthMiddleware : Authorization 헤더에서 Bearer 토큰을 추출하고 검증
//
// 성공 시: ctx에 *JWTClaims 주입 후 Next()
// 실패 시: 401 반환 및 요청 중단 (Abort)
//
// 사용법:
//
//	router.GET("/api/v1/users/me", core.AuthMiddleware(jwtManager), handler.GetMe)
func AuthMiddleware(jm *JWTManager) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// ── 1. Authorization 헤더 추출 ──────────────────────────────
		authHeader := ctx.GetHeader("Authorization")
		if authHeader == "" {
			abortUnauthorized(ctx, "Authorization 헤더가 없습니다")
			return
		}

		// ── 2. "Bearer <token>" 형식 검증 ───────────────────────────
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			abortUnauthorized(ctx, "잘못된 Authorization 헤더 형식입니다")
			return
		}
		tokenStr := strings.TrimSpace(parts[1])

		// ── 3. JWT 서명 및 클레임 검증 ──────────────────────────────
		claims, err := jm.VerifyAccessToken(tokenStr)
		if err != nil {
			abortUnauthorized(ctx, "유효하지 않거나 만료된 토큰입니다")
			return
		}

		// ── 4. Claims를 컨텍스트에 주입 → 핸들러에서 꺼내 사용 ─────
		ctx.Set(CtxClaimsKey, claims)
		ctx.Next()
	}
}

// ============================================================
// 2. 관리자 권한 미들웨어
// ============================================================

// AdminMiddleware : role == "admin" 여부 검증
//
// ⚠️ 반드시 AuthMiddleware 다음에 체이닝해야 함
//
// 사용법:
//
//	admin := router.Group("/api/v1/spatial/gateways")
//	admin.Use(core.AuthMiddleware(jm), core.AdminMiddleware())
func AdminMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		claims, ok := GetClaims(ctx)
		if !ok {
			abortUnauthorized(ctx, "인증 정보가 없습니다")
			return
		}

		if claims.Role != "admin" {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": ErrForbidden.Error(),
			})
			return
		}

		ctx.Next()
	}
}

// ============================================================
// 3. 헬퍼 함수
// ============================================================

// GetClaims : Gin 컨텍스트에서 JWTClaims를 타입 안전하게 추출
//
// 핸들러에서 아래와 같이 사용:
//
//	claims, ok := core.GetClaims(ctx)
func GetClaims(ctx *gin.Context) (*JWTClaims, bool) {
	val, exists := ctx.Get(CtxClaimsKey)
	if !exists {
		return nil, false
	}
	claims, ok := val.(*JWTClaims)
	return claims, ok
}

// abortUnauthorized : 401 응답 + 요청 중단 (공통 처리)
func abortUnauthorized(ctx *gin.Context, msg string) {
	ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
		"error": msg,
	})
}
