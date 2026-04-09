package core

// core/jwt.go
// Last Mile 프로젝트 — JWT 발급/검증 유틸리티
//
// 보안 설계 원칙:
//   - 알고리즘 혼용(Algorithm Confusion) 공격 방어:
//     jws.WithKey()로 파싱 시 알고리즘을 명시 강제 → "alg: none" 공격 원천 차단
//   - Access Token  : RS256 (비대칭) — 향후 서비스 분리 시 공개키만 배포 가능
//   - Refresh Token : HS256 (대칭)  — 서버 내부에서만 검증, 단순성 우선
//   - JWE 확장: lestrrat-go/jwx/v2 사용으로 암호화 레이어 추가 가능 (구조 변경 없이)

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

// ============================================================
// 1. 설정 구조체
// ============================================================

// JWTConfig : JWT 발급에 필요한 키/만료 시간 설정
// 실제 운영에서는 RSA 키를 환경변수 또는 KMS에서 로드
type JWTConfig struct {
	// Access Token: RSA 키 쌍 (RS256)
	RSAPrivateKey *rsa.PrivateKey
	RSAPublicKey  *rsa.PublicKey

	// Refresh Token: HMAC 시크릿 (HS256)
	RefreshSecret []byte

	// 만료 시간
	AccessTokenTTL  time.Duration // 권장: 15분
	RefreshTokenTTL time.Duration // 권장: 7일

	Issuer string // "last-mile-api"
}

// TokenPair : 로그인/갱신 시 응답하는 토큰 쌍
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"` // Access Token 만료 시각
}

// JWTClaims : Access Token에서 추출한 클레임 (미들웨어 → 핸들러 전달용)
type JWTClaims struct {
	UserID string
	Email  string
	Role   string
}

// ============================================================
// 2. JWTManager (발급 / 검증 담당)
// ============================================================

// JWTManager : JWT 발급 및 검증 기능을 캡슐화한 구조체
type JWTManager struct {
	cfg JWTConfig
}

// NewJWTManager : JWTConfig를 주입받아 JWTManager 생성
//
// 운영 환경에서는 NewJWTManagerFromEnv()를 통해 환경변수에서 로드 권장
func NewJWTManager(cfg JWTConfig) (*JWTManager, error) {
	if cfg.RSAPrivateKey == nil || cfg.RSAPublicKey == nil {
		return nil, errors.New("RSA 키 쌍이 설정되지 않았습니다")
	}
	if len(cfg.RefreshSecret) < 32 {
		return nil, errors.New("Refresh Secret은 최소 32바이트 이상이어야 합니다")
	}
	if cfg.AccessTokenTTL == 0 {
		cfg.AccessTokenTTL = 15 * time.Minute
	}
	if cfg.RefreshTokenTTL == 0 {
		cfg.RefreshTokenTTL = 7 * 24 * time.Hour
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "last-mile-api"
	}
	return &JWTManager{cfg: cfg}, nil
}

// NewJWTManagerWithGeneratedKey : 개발/테스트용 — RSA 키 자동 생성
//
// ⚠️ 프로덕션에서는 절대 사용 금지. 서버 재시작 시 기존 토큰 전부 무효화됨.
func NewJWTManagerWithGeneratedKey(refreshSecret []byte) (*JWTManager, error) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("RSA 키 생성 실패: %w", err)
	}
	return NewJWTManager(JWTConfig{
		RSAPrivateKey:   privateKey,
		RSAPublicKey:    &privateKey.PublicKey,
		RefreshSecret:   refreshSecret,
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 7 * 24 * time.Hour,
		Issuer:          "last-mile-api",
	})
}

// ============================================================
// 3. Access Token 발급 (RS256)
// ============================================================

// IssueAccessToken : 사용자 정보를 담은 RS256 서명 JWT 발급
//
// Claim 구성:
//   - "sub"  : userID (표준 Subject 클레임)
//   - "email": 사용자 이메일
//   - "role" : "user" | "admin"
//   - "iss"  : Issuer ("last-mile-api")
//   - "iat"  : 발급 시각
//   - "exp"  : 만료 시각 (AccessTokenTTL 후)
func (m *JWTManager) IssueAccessToken(userID, email, role string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.cfg.AccessTokenTTL)

	// lestrrat-go/jwx/v2: 타입 안전한 빌더 패턴으로 클레임 구성
	token, err := jwt.NewBuilder().
		Issuer(m.cfg.Issuer).
		Subject(userID). // "sub" = userID
		IssuedAt(now).
		Expiration(expiresAt).
		Claim("email", email). // 커스텀 클레임
		Claim("role", role).
		Build()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("Access Token 빌드 실패: %w", err)
	}

	// RS256으로 서명 — 알고리즘을 코드에서 명시 (혼용 공격 방어)
	signed, err := jwt.Sign(token, jwt.WithKey(jwa.RS256, m.cfg.RSAPrivateKey))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("Access Token 서명 실패: %w", err)
	}

	return string(signed), expiresAt, nil
}

// ============================================================
// 4. Refresh Token 발급 (HS256)
// ============================================================

// IssueRefreshToken : HS256 서명 Refresh Token 발급
//
// Refresh Token에는 최소한의 클레임만 포함 (sub만)
// 실제 유효성은 DB의 refresh_tokens 테이블에서 확인 (Token Rotation)
func (m *JWTManager) IssueRefreshToken(userID string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(m.cfg.RefreshTokenTTL)

	token, err := jwt.NewBuilder().
		Issuer(m.cfg.Issuer).
		Subject(userID).
		IssuedAt(now).
		Expiration(expiresAt).
		Build()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("Refresh Token 빌드 실패: %w", err)
	}

	// HS256으로 서명
	signed, err := jwt.Sign(token, jwt.WithKey(jwa.HS256, m.cfg.RefreshSecret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("Refresh Token 서명 실패: %w", err)
	}

	return string(signed), expiresAt, nil
}

// ============================================================
// 5. 토큰 검증
// ============================================================

// VerifyAccessToken : Access Token 파싱 및 클레임 추출
//
// 보안 포인트:
//   - jwt.WithKey(jwa.RS256, ...) → RS256 알고리즘 외 거부 (Algorithm Confusion 방어)
//   - jwt.WithValidate(true)      → exp / iat / iss 자동 검증
//   - jwt.WithIssuer(...)         → Issuer 불일치 시 거부
func (m *JWTManager) VerifyAccessToken(tokenStr string) (*JWTClaims, error) {
	parsed, err := jwt.Parse(
		[]byte(tokenStr),
		jwt.WithKey(jwa.RS256, m.cfg.RSAPublicKey), // 알고리즘 강제 명시
		jwt.WithValidate(true),                     // exp/iat/nbf 자동 검증
		jwt.WithIssuer(m.cfg.Issuer),
	)
	if err != nil {
		return nil, ErrTokenInvalid
	}

	claims, err := extractClaims(parsed)
	if err != nil {
		return nil, err
	}

	return claims, nil
}

// VerifyRefreshToken : Refresh Token 파싱 및 userID 추출
//
// DB 조회 전 1차 서명 검증 용도
// 최종 유효성은 DB의 revoked / expires_at 컬럼으로 2차 확인 필요
func (m *JWTManager) VerifyRefreshToken(tokenStr string) (userID string, err error) {
	parsed, err := jwt.Parse(
		[]byte(tokenStr),
		jwt.WithKey(jwa.HS256, m.cfg.RefreshSecret), // HS256 알고리즘 강제
		jwt.WithValidate(true),
		jwt.WithIssuer(m.cfg.Issuer),
	)
	if err != nil {
		return "", ErrTokenInvalid
	}

	return parsed.Subject(), nil
}

// ============================================================
// 6. 유틸리티
// ============================================================

// HashToken : Refresh Token 원문을 SHA-256으로 해싱
//
// DB에는 원문이 아닌 해시만 저장 (토큰 탈취 시 피해 최소화)
func HashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

// extractClaims : jwt.Token에서 JWTClaims 구조체로 변환
func extractClaims(token jwt.Token) (*JWTClaims, error) {
	email, ok := token.Get("email")
	if !ok {
		return nil, fmt.Errorf("email 클레임 누락")
	}
	role, ok := token.Get("role")
	if !ok {
		return nil, fmt.Errorf("role 클레임 누락")
	}

	return &JWTClaims{
		UserID: token.Subject(),
		Email:  fmt.Sprintf("%v", email),
		Role:   fmt.Sprintf("%v", role),
	}, nil
}

// ============================================================
// 7. 도메인 에러
// ============================================================

var (
	ErrTokenInvalid = errors.New("유효하지 않거나 만료된 토큰입니다")
	ErrTokenExpired = errors.New("토큰이 만료되었습니다")
	ErrUnauthorized = errors.New("인증이 필요합니다")
	ErrForbidden    = errors.New("접근 권한이 없습니다")
)
