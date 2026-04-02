// users/service.go
// Last Mile 프로젝트 — Users 도메인 비즈니스 로직
//
// 보안 설계 원칙:
//   - Timing Attack 방어: 사용자 미존재 시에도 bcrypt 연산을 수행하여
//     응답 시간을 동일하게 유지 (측정 기반 이메일 열거 공격 차단)
//   - Token Rotation: Refresh 시 기존 토큰 즉시 무효화 후 신규 발급
//   - bcrypt cost: 12 (OWASP 권장치, 약 250~300ms)
//   - 비밀번호 복잡성: 대/소문자 + 숫자 + 특수문자 + 최소 8자

package users

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"golang.org/x/crypto/bcrypt"

	"last_mile_backend/core"
)

// ============================================================
// 1. 서비스 인터페이스 및 생성자
// ============================================================

// UserService : Users 도메인 비즈니스 로직 계약
type UserService interface {
	SignUp(ctx context.Context, req SignUpRequest) (*SignUpResponse, error)
	Login(ctx context.Context, req LoginRequest) (*core.TokenPair, error)
	RefreshTokens(ctx context.Context, refreshToken string) (*core.TokenPair, error)
	GetMe(ctx context.Context, userID string) (*UserProfileResponse, error)
	UpdatePreferences(ctx context.Context, userID string, req UpdatePreferencesRequest) (*UserPreferences, error)
	DeleteMe(ctx context.Context, userID string) error
}

// userServiceImpl : UserService 구현체
type userServiceImpl struct {
	repo UserRepository
	jwt  *core.JWTManager
}

// NewUserService : 의존성 주입 생성자
// 서버 시작 시 딱 한 번 진짜 bcrypt 해시 생성 (Timing Attack 방어용)
var dummyHashBytes, _ = bcrypt.GenerateFromPassword(
	[]byte("dummy-password-for-timing-attack-prevention"),
	12,
)

func NewUserService(repo UserRepository, jm *core.JWTManager) UserService {
	return &userServiceImpl{repo: repo, jwt: jm}
}

// ============================================================
// 2. 요청/응답 DTO
// ============================================================

// SignUpRequest : POST /api/v1/users/signup 요청 바디
type SignUpRequest struct {
	Email     string `json:"email"      binding:"required,email"`
	Password  string `json:"password"   binding:"required"`
	UserType  string `json:"user_type"  binding:"required,oneof=standard wheelchair stroller"`
	AdminCode string `json:"admin_code" binding:"omitempty"`
}

// SignUpResponse : 회원가입 응답 (토큰 포함)
type SignUpResponse struct {
	User   *User           `json:"user"`
	Tokens *core.TokenPair `json:"tokens"`
}

// LoginRequest : POST /api/v1/users/login 요청 바디
type LoginRequest struct {
	Email    string `json:"email"    binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// UserProfileResponse : GET /api/v1/users/me 응답
type UserProfileResponse struct {
	User        *User            `json:"user"`
	Preferences *UserPreferences `json:"preferences"`
}

// UpdatePreferencesRequest : PATCH /api/v1/users/me/preferences 요청 바디
// 모든 필드 포인터: nil이면 업데이트 대상에서 제외 (부분 업데이트)
type UpdatePreferencesRequest struct {
	StairAvoidance *int `json:"stair_avoidance" binding:"omitempty,min=0,max=3"`
	SlopeAvoidance *int `json:"slope_avoidance" binding:"omitempty,min=0,max=3"`
	SafetyPriority *int `json:"safety_priority" binding:"omitempty,min=0,max=3"`
	MainRoadPrefer *int `json:"main_road_prefer" binding:"omitempty,min=0,max=3"`
}

// ============================================================
// 3. 회원가입
// ============================================================

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// SignUp : 계정 생성 → 기본 가중치 초기화 → 토큰 발급
func (s *userServiceImpl) SignUp(
	ctx context.Context,
	req SignUpRequest,
) (*SignUpResponse, error) {
	req.Email = normalizeEmail(req.Email)

	// ── 1. 비밀번호 복잡성 검증 ────────────────────────────────────
	if err := validatePassword(req.Password); err != nil {
		return nil, err
	}

	// ── 2. bcrypt 해싱 (cost=12, OWASP 권장) ─────────────────────
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		return nil, fmt.Errorf("비밀번호 해싱 실패: %w", err)
	}

	// ── 3. 사용자 DB 저장 ─────────────────────────────────────────
	role := "user"
	if strings.TrimSpace(req.AdminCode) != "" {
		expected := strings.TrimSpace(os.Getenv("ADMIN_SIGNUP_CODE"))
		if expected == "" {
			return nil, errors.New("관리자 가입이 비활성화되어 있습니다")
		}
		if strings.TrimSpace(req.AdminCode) != expected {
			return nil, errors.New("관리자 초대 코드가 올바르지 않습니다")
		}
		role = "admin"
	}

	newUser := &User{
		Email:        req.Email,
		PasswordHash: string(hash),
		UserType:     req.UserType,
		Role:         role,
	}
	createdUser, err := s.repo.CreateUser(ctx, newUser)
	if err != nil {
		return nil, err // ErrEmailAlreadyExists 포함
	}

	// ── 4. 기본 가중치 설정 초기화 (모두 0) ──────────────────────
	defaultPrefs := &UserPreferences{
		UserID:         createdUser.ID,
		StairAvoidance: 0,
		SlopeAvoidance: 0,
		SafetyPriority: 0,
		MainRoadPrefer: 0,
	}
	if err := s.repo.CreatePreferences(ctx, defaultPrefs); err != nil {
		// 가중치 생성 실패 시 로그 기록 후 계속 진행 (핵심 기능이 아님)
		// 운영 환경에서는 여기에 logger.Error() 추가
		_ = err
	}

	// ── 5. 토큰 발급 ──────────────────────────────────────────────
	tokens, err := s.issueTokenPair(ctx, createdUser)
	if err != nil {
		return nil, err
	}

	return &SignUpResponse{User: createdUser, Tokens: tokens}, nil
}

// ============================================================
// 4. 로그인
// ============================================================

// Login : 이메일/비밀번호 검증 → 토큰 발급
//
// Timing Attack 방어:
//   - 사용자가 존재하지 않아도 bcrypt.CompareHashAndPassword를 반드시 실행
//   - 더미 해시를 사용하여 응답 시간을 일정하게 유지
//   - 이메일 존재 여부를 응답 시간으로 추론하는 공격 차단
func (s *userServiceImpl) Login(
	ctx context.Context,
	req LoginRequest,
) (*core.TokenPair, error) {
	req.Email = normalizeEmail(req.Email)

	// ── 1. 이메일로 사용자 조회 ────────────────────────────────────
	user, repoErr := s.repo.GetUserByEmail(ctx, req.Email)

	// ── 2. bcrypt 비교 — 사용자 존재 여부와 무관하게 반드시 실행 ──
	var hashToCompare []byte
	if repoErr == nil {
		hashToCompare = []byte(user.PasswordHash)
	} else {
		hashToCompare = dummyHashBytes // 진짜 bcrypt 해시 사용
	}

	compareErr := bcrypt.CompareHashAndPassword(
		hashToCompare,
		[]byte(req.Password),
	)

	// ── 3. 에러 판정 (조회 실패 OR 비밀번호 불일치) ───────────────
	// 두 에러를 분리하지 않음 → 이메일 열거 공격 방지
	if repoErr != nil || compareErr != nil {
		return nil, ErrInvalidCredentials
	}

	// ── 4. 토큰 발급 ──────────────────────────────────────────────
	return s.issueTokenPair(ctx, user)
}

// ============================================================
// 5. Token Rotation (토큰 갱신)
// ============================================================

// RefreshTokens : 유효한 Refresh Token으로 새 토큰 쌍 발급
//
// Token Rotation 전략:
//  1. Refresh Token 서명 검증 (JWT 레벨)
//  2. DB에서 해시 조회 → 유효성/만료/revoked 확인
//  3. 기존 Refresh Token 즉시 무효화 (Revoke)
//  4. 새 Access + Refresh Token 쌍 발급 및 저장
//
// Refresh Token 재사용 공격 탐지:
//   - 이미 revoked된 토큰으로 갱신 시도 → 해당 사용자 모든 토큰 무효화
func (s *userServiceImpl) RefreshTokens(
	ctx context.Context,
	refreshToken string,
) (*core.TokenPair, error) {
	// ── 1. JWT 서명 검증 (1차) ─────────────────────────────────────
	userID, err := s.jwt.VerifyRefreshToken(refreshToken)
	if err != nil {
		return nil, ErrTokenInvalid
	}

	// ── 2. DB에서 해시 조회 (2차: revoked / expires_at 확인) ──────
	tokenHash := core.HashToken(refreshToken)
	storedToken, err := s.repo.GetRefreshToken(ctx, tokenHash)
	if err != nil {
		// GetRefreshToken이 ErrTokenInvalid를 반환한다면 재사용 공격 가능성
		// 해당 사용자의 모든 토큰을 무효화하여 피해 최소화
		_ = s.repo.RevokeAllUserTokens(ctx, userID)
		return nil, ErrTokenInvalid
	}

	// ── 3. 기존 Refresh Token 즉시 무효화 (Token Rotation 핵심) ──
	if err := s.repo.RevokeRefreshToken(ctx, storedToken.TokenHash); err != nil {
		return nil, fmt.Errorf("기존 토큰 무효화 실패: %w", err)
	}

	// ── 4. 사용자 정보 조회 (새 토큰에 최신 role 반영) ───────────
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// ── 5. 새 토큰 쌍 발급 ────────────────────────────────────────
	return s.issueTokenPair(ctx, user)
}

// ============================================================
// 6. 프로필 및 가중치
// ============================================================

// GetMe : 현재 사용자 프로필 + 가중치 설정 조회
func (s *userServiceImpl) GetMe(
	ctx context.Context,
	userID string,
) (*UserProfileResponse, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	prefs, err := s.repo.GetPreferences(ctx, userID)
	if err != nil {
		// 가중치 없으면 기본값 반환 (회원가입 직후 엣지케이스 대비)
		prefs = &UserPreferences{UserID: userID}
	}

	return &UserProfileResponse{User: user, Preferences: prefs}, nil
}

// UpdatePreferences : 가중치 설정 부분 업데이트 (PATCH)
//
// nil 포인터 필드는 기존 값 유지 (부분 업데이트 시맨틱)
func (s *userServiceImpl) UpdatePreferences(
	ctx context.Context,
	userID string,
	req UpdatePreferencesRequest,
) (*UserPreferences, error) {
	// ── 1. 기존 설정 조회 ─────────────────────────────────────────
	current, err := s.repo.GetPreferences(ctx, userID)
	if err != nil {
		// 가중치 레코드 없으면 기본값으로 시작
		current = &UserPreferences{UserID: userID}
	}

	// ── 2. 변경된 필드만 덮어쓰기 ────────────────────────────────
	if req.StairAvoidance != nil {
		current.StairAvoidance = *req.StairAvoidance
	}
	if req.SlopeAvoidance != nil {
		current.SlopeAvoidance = *req.SlopeAvoidance
	}
	if req.SafetyPriority != nil {
		current.SafetyPriority = *req.SafetyPriority
	}
	if req.MainRoadPrefer != nil {
		current.MainRoadPrefer = *req.MainRoadPrefer
	}

	// ── 3. DB UPSERT ──────────────────────────────────────────────
	if err := s.repo.UpdatePreferences(ctx, current); err != nil {
		return nil, err
	}

	return current, nil
}

// ============================================================
// 7. 회원 탈퇴
// ============================================================

// DeleteMe : Soft Delete + PII 익명화 + 모든 토큰 무효화
func (s *userServiceImpl) DeleteMe(
	ctx context.Context,
	userID string,
) error {
	// repository.SoftDeleteUser가 트랜잭션으로
	// users 익명화 + refresh_tokens revoke를 원자적으로 처리
	return s.repo.SoftDeleteUser(ctx, userID)
}

// ============================================================
// 8. 내부 헬퍼
// ============================================================

// issueTokenPair : Access + Refresh Token 발급 후 DB 저장
// 로그인, 회원가입, 토큰 갱신에서 공통으로 사용
func (s *userServiceImpl) issueTokenPair(
	ctx context.Context,
	user *User,
) (*core.TokenPair, error) {
	// Access Token 발급
	accessToken, expiresAt, err := s.jwt.IssueAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		return nil, fmt.Errorf("Access Token 발급 실패: %w", err)
	}

	// Refresh Token 발급
	refreshToken, refreshExpiresAt, err := s.jwt.IssueRefreshToken(user.ID)
	if err != nil {
		return nil, fmt.Errorf("Refresh Token 발급 실패: %w", err)
	}

	// Refresh Token 해시 저장 (원문이 아닌 SHA-256 해시)
	rt := &RefreshToken{
		UserID:    user.ID,
		TokenHash: core.HashToken(refreshToken),
		ExpiresAt: refreshExpiresAt,
	}
	if err := s.repo.SaveRefreshToken(ctx, rt); err != nil {
		return nil, fmt.Errorf("Refresh Token 저장 실패: %w", err)
	}

	return &core.TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// ============================================================
// 9. 비밀번호 복잡성 검증
// ============================================================

// validatePassword : OWASP 권장 비밀번호 정책 검증
//
// 요구사항:
//   - 최소 8자
//   - 대문자 1개 이상
//   - 소문자 1개 이상
//   - 숫자 1개 이상
//   - 특수문자 1개 이상
func validatePassword(pw string) error {
	if len(pw) < 8 {
		return ErrPasswordTooWeak("최소 8자 이상이어야 합니다")
	}

	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, ch := range pw {
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsDigit(ch):
			hasDigit = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSpecial = true
		}
	}

	if !hasUpper {
		return ErrPasswordTooWeak("대문자를 1개 이상 포함해야 합니다")
	}
	if !hasLower {
		return ErrPasswordTooWeak("소문자를 1개 이상 포함해야 합니다")
	}
	if !hasDigit {
		return ErrPasswordTooWeak("숫자를 1개 이상 포함해야 합니다")
	}
	if !hasSpecial {
		return ErrPasswordTooWeak("특수문자를 1개 이상 포함해야 합니다")
	}

	return nil
}

// ============================================================
// 10. 도메인 에러
// ============================================================

// ErrPasswordTooWeak : 비밀번호 복잡성 미충족 에러 (메시지 포함)
type ErrPasswordTooWeak string

func (e ErrPasswordTooWeak) Error() string {
	return fmt.Sprintf("비밀번호가 너무 약합니다: %s", string(e))
}

var (
	ErrInvalidCredentials = fmt.Errorf("이메일 또는 비밀번호가 올바르지 않습니다")
)
