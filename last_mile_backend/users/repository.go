// users/repository.go
// Last Mile 프로젝트 — Users 도메인 데이터 접근 레이어
//
// 보안 원칙:
//   - 모든 쿼리: $N 바인딩 변수 (SQL Injection 원천 차단)
//   - 비밀번호 해시 조회 범위 최소화 (GetByEmail만 해시 반환)
//   - Soft Delete: 회원 탈퇴 시 PII 즉시 익명화, deleted_at 타임스탬프만 기록

package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ============================================================
// 1. 도메인 모델
// ============================================================

// User : users 테이블 매핑 구조체
// json:"-" 태그로 password_hash가 절대 API 응답에 노출되지 않도록 강제
type User struct {
	ID           string     `db:"id"            json:"id"`
	Email        string     `db:"email"         json:"email"`
	PasswordHash string     `db:"password_hash" json:"-"` // ← 직렬화 완전 차단
	UserType     string     `db:"user_type"     json:"user_type"`
	Role         string     `db:"role"          json:"role"`
	IsActive     bool       `db:"is_active"     json:"is_active"`
	CreatedAt    time.Time  `db:"created_at"    json:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"    json:"updated_at"`
	DeletedAt    *time.Time `db:"deleted_at"    json:"-"` // Soft Delete 타임스탬프
}

// UserPreferences : user_preferences 테이블 매핑 구조체
type UserPreferences struct {
	UserID         string    `db:"user_id"          json:"user_id"`
	StairAvoidance int       `db:"stair_avoidance"  json:"stair_avoidance"`
	SlopeAvoidance int       `db:"slope_avoidance"  json:"slope_avoidance"`
	SafetyPriority int       `db:"safety_priority"  json:"safety_priority"`
	MainRoadPrefer int       `db:"main_road_prefer" json:"main_road_prefer"`
	UpdatedAt      time.Time `db:"updated_at"       json:"updated_at"`
}

// RefreshToken : refresh_tokens 테이블 매핑 구조체
type RefreshToken struct {
	ID        string    `db:"id"`
	UserID    string    `db:"user_id"`
	TokenHash string    `db:"token_hash"` // Refresh Token의 SHA-256 해시
	ExpiresAt time.Time `db:"expires_at"`
	Revoked   bool      `db:"revoked"`
	CreatedAt time.Time `db:"created_at"`
}

// ============================================================
// 2. UserRepository 인터페이스
// ============================================================

// UserRepository : Users 도메인 DB 접근 계약
// service.go가 이 인터페이스에만 의존 (DIP 원칙)
type UserRepository interface {
	// 사용자 계정
	CreateUser(ctx context.Context, u *User) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id string) (*User, error)
	SoftDeleteUser(ctx context.Context, id string) error

	// 가중치 설정
	CreatePreferences(ctx context.Context, prefs *UserPreferences) error
	GetPreferences(ctx context.Context, userID string) (*UserPreferences, error)
	UpdatePreferences(ctx context.Context, prefs *UserPreferences) error

	// Refresh Token
	SaveRefreshToken(ctx context.Context, rt *RefreshToken) error
	GetRefreshToken(ctx context.Context, tokenHash string) (*RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, tokenHash string) error
	RevokeAllUserTokens(ctx context.Context, userID string) error
}

// ============================================================
// 3. PostgresUserRepository 구조체 및 생성자
// ============================================================

// PostgresUserRepository : UserRepository 인터페이스 구현체
type PostgresUserRepository struct {
	db *sqlx.DB
}

// NewPostgresUserRepository : DB 커넥션 풀 주입
func NewPostgresUserRepository(db *sqlx.DB) *PostgresUserRepository {
	return &PostgresUserRepository{db: db}
}

// ============================================================
// 4. 사용자 계정 CRUD
// ============================================================

// CreateUser : 새 사용자 INSERT
// password_hash는 service.go에서 bcrypt 처리 후 전달됨
func (r *PostgresUserRepository) CreateUser(
	ctx context.Context,
	u *User,
) (*User, error) {
	// ── 이메일 중복 체크를 INSERT 전에 별도 수행하지 않음 ──────────────
	// UNIQUE 제약이 DB 레벨에서 보장하므로 pq.Error 코드로 판별
	// (SELECT → INSERT 사이의 레이스 컨디션 방지)
	const query = `
		INSERT INTO users (email, password_hash, user_type, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, user_type, role, is_active, created_at, updated_at
	`
	var created User
	err := r.db.QueryRowxContext(ctx, query,
		u.Email,        // $1
		u.PasswordHash, // $2 — bcrypt 해시
		u.UserType,     // $3
		u.Role,         // $4 — 기본은 user, 관리자 초대코드로 admin 가능
	).StructScan(&created)

	if err != nil {
		// PostgreSQL UNIQUE 제약 위반 (error code 23505)
		if isUniqueViolation(err) {
			return nil, ErrEmailAlreadyExists
		}
		return nil, fmt.Errorf("사용자 생성 쿼리 실패: %w", err)
	}

	return &created, nil
}

// GetUserByEmail : 이메일로 사용자 조회 (로그인 시 사용)
// password_hash 포함 — 서비스 레이어 내부에서만 사용, 절대 응답에 포함하지 말 것
func (r *PostgresUserRepository) GetUserByEmail(
	ctx context.Context,
	email string,
) (*User, error) {
	const query = `
		SELECT id, email, password_hash, user_type, role, is_active, created_at, updated_at
		FROM users
		WHERE
			email = $1         -- $1 바인딩: 이메일 Injection 방지
			AND deleted_at IS NULL
			AND is_active = TRUE
	`
	var u User
	err := r.db.QueryRowxContext(ctx, query, email).StructScan(&u)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, ErrUserNotFound
	case err != nil:
		return nil, fmt.Errorf("이메일 조회 쿼리 실패: %w", err)
	}

	return &u, nil
}

// GetUserByID : ID로 사용자 조회 (JWT 검증 후 사용자 정보 로드)
// password_hash 미포함 — 인증 후 프로필 조회 목적
func (r *PostgresUserRepository) GetUserByID(
	ctx context.Context,
	id string,
) (*User, error) {
	const query = `
		SELECT id, email, user_type, role, is_active, created_at, updated_at
		FROM users
		WHERE
			id = $1            -- $1 바인딩: UUID
			AND deleted_at IS NULL
			AND is_active = TRUE
	`
	var u User
	err := r.db.QueryRowxContext(ctx, query, id).StructScan(&u)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, ErrUserNotFound
	case err != nil:
		return nil, fmt.Errorf("ID 조회 쿼리 실패: %w", err)
	}

	return &u, nil
}

// SoftDeleteUser : 회원 탈퇴 — PII 즉시 익명화 + deleted_at 기록
//
// GDPR/개인정보보호법 준수:
//   - email: 복구 불가 형태로 익명화 (UUID 기반 더미 이메일)
//   - password_hash: 빈 문자열로 덮어쓰기
//   - deleted_at: 탈퇴 시각 기록 (법적 보존 기간 관리)
//   - Refresh Token: 모두 즉시 만료 처리
func (r *PostgresUserRepository) SoftDeleteUser(
	ctx context.Context,
	id string,
) error {
	// 트랜잭션으로 users + refresh_tokens 동시 처리
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("트랜잭션 시작 실패: %w", err)
	}
	defer tx.Rollback() // 실패 시 롤백 보장

	// PII 익명화 + Soft Delete
	const anonymizeQuery = `
		UPDATE users
		SET
			email         = 'deleted_' || id || '@removed.invalid', -- $1
			password_hash = '',
			is_active     = FALSE,
			deleted_at    = NOW(),
			updated_at    = NOW()
		WHERE
			id = $1
			AND deleted_at IS NULL
	`
	result, err := tx.ExecContext(ctx, anonymizeQuery, id)
	if err != nil {
		return fmt.Errorf("사용자 익명화 쿼리 실패: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return ErrUserNotFound
	}

	// 모든 Refresh Token 즉시 무효화
	const revokeQuery = `
		UPDATE refresh_tokens
		SET revoked = TRUE
		WHERE user_id = $1 AND revoked = FALSE
	`
	if _, err := tx.ExecContext(ctx, revokeQuery, id); err != nil {
		return fmt.Errorf("토큰 무효화 실패: %w", err)
	}

	return tx.Commit()
}

// ============================================================
// 5. 가중치 설정 (user_preferences)
// ============================================================

// CreatePreferences : 회원가입 시 기본 가중치 설정 생성 (모두 0으로 초기화)
func (r *PostgresUserRepository) CreatePreferences(
	ctx context.Context,
	prefs *UserPreferences,
) error {
	const query = `
		INSERT INTO user_preferences (user_id, stair_avoidance, slope_avoidance, safety_priority, main_road_prefer)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id) DO NOTHING -- 중복 insert 방어
	`
	_, err := r.db.ExecContext(ctx, query,
		prefs.UserID,         // $1
		prefs.StairAvoidance, // $2
		prefs.SlopeAvoidance, // $3
		prefs.SafetyPriority, // $4
		prefs.MainRoadPrefer, // $5
	)
	if err != nil {
		return fmt.Errorf("기본 가중치 설정 생성 실패: %w", err)
	}
	return nil
}

// GetPreferences : 사용자 가중치 설정 조회
func (r *PostgresUserRepository) GetPreferences(
	ctx context.Context,
	userID string,
) (*UserPreferences, error) {
	const query = `
		SELECT user_id, stair_avoidance, slope_avoidance, safety_priority, main_road_prefer, updated_at
		FROM user_preferences
		WHERE user_id = $1  -- $1 바인딩
	`
	var prefs UserPreferences
	err := r.db.QueryRowxContext(ctx, query, userID).StructScan(&prefs)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, ErrPreferencesNotFound
	case err != nil:
		return nil, fmt.Errorf("가중치 설정 조회 실패: %w", err)
	}

	return &prefs, nil
}

// UpdatePreferences : 사용자 가중치 설정 업데이트 (PATCH)
// UPSERT 방식으로 없으면 생성, 있으면 업데이트
func (r *PostgresUserRepository) UpdatePreferences(
	ctx context.Context,
	prefs *UserPreferences,
) error {
	const query = `
		INSERT INTO user_preferences
			(user_id, stair_avoidance, slope_avoidance, safety_priority, main_road_prefer, updated_at)
		VALUES
			($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			stair_avoidance  = EXCLUDED.stair_avoidance,  -- $2
			slope_avoidance  = EXCLUDED.slope_avoidance,  -- $3
			safety_priority  = EXCLUDED.safety_priority,  -- $4
			main_road_prefer = EXCLUDED.main_road_prefer, -- $5
			updated_at       = NOW()
	`
	_, err := r.db.ExecContext(ctx, query,
		prefs.UserID,         // $1
		prefs.StairAvoidance, // $2
		prefs.SlopeAvoidance, // $3
		prefs.SafetyPriority, // $4
		prefs.MainRoadPrefer, // $5
	)
	if err != nil {
		return fmt.Errorf("가중치 설정 업데이트 실패: %w", err)
	}
	return nil
}

// ============================================================
// 6. Refresh Token 관리
// ============================================================

// SaveRefreshToken : 새 Refresh Token 해시 저장
func (r *PostgresUserRepository) SaveRefreshToken(
	ctx context.Context,
	rt *RefreshToken,
) error {
	const query = `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)  -- 모두 바인딩 변수
	`
	_, err := r.db.ExecContext(ctx, query,
		rt.UserID,    // $1
		rt.TokenHash, // $2 — SHA-256 해시값
		rt.ExpiresAt, // $3
	)
	if err != nil {
		return fmt.Errorf("Refresh Token 저장 실패: %w", err)
	}
	return nil
}

// GetRefreshToken : 토큰 해시로 Refresh Token 조회 (갱신 시)
func (r *PostgresUserRepository) GetRefreshToken(
	ctx context.Context,
	tokenHash string,
) (*RefreshToken, error) {
	const query = `
		SELECT id, user_id, token_hash, expires_at, revoked, created_at
		FROM refresh_tokens
		WHERE
			token_hash = $1       -- $1 바인딩
			AND revoked = FALSE
			AND expires_at > NOW()
	`
	var rt RefreshToken
	err := r.db.QueryRowxContext(ctx, query, tokenHash).StructScan(&rt)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, ErrTokenInvalid
	case err != nil:
		return nil, fmt.Errorf("Refresh Token 조회 실패: %w", err)
	}

	return &rt, nil
}

// RevokeRefreshToken : 단일 Refresh Token 무효화 (로그아웃)
func (r *PostgresUserRepository) RevokeRefreshToken(
	ctx context.Context,
	tokenHash string,
) error {
	const query = `
		UPDATE refresh_tokens
		SET revoked = TRUE
		WHERE token_hash = $1  -- $1 바인딩
	`
	_, err := r.db.ExecContext(ctx, query, tokenHash)
	if err != nil {
		return fmt.Errorf("Refresh Token 무효화 실패: %w", err)
	}
	return nil
}

// RevokeAllUserTokens : 특정 사용자의 모든 토큰 무효화 (비밀번호 변경, 계정 탈퇴)
func (r *PostgresUserRepository) RevokeAllUserTokens(
	ctx context.Context,
	userID string,
) error {
	const query = `
		UPDATE refresh_tokens
		SET revoked = TRUE
		WHERE user_id = $1 AND revoked = FALSE  -- $1 바인딩
	`
	_, err := r.db.ExecContext(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("전체 토큰 무효화 실패: %w", err)
	}
	return nil
}

// ============================================================
// 7. 도메인 에러 정의 (sentinel errors)
// ============================================================

var (
	ErrEmailAlreadyExists  = errors.New("이미 사용 중인 이메일입니다")
	ErrUserNotFound        = errors.New("사용자를 찾을 수 없습니다")
	ErrPreferencesNotFound = errors.New("가중치 설정을 찾을 수 없습니다")
	ErrTokenInvalid        = errors.New("유효하지 않거나 만료된 토큰입니다")
)

// isUniqueViolation : PostgreSQL UNIQUE 제약 위반 에러 판별
// github.com/lib/pq의 pq.Error를 사용

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return pqErr.Code == "23505"
	}
	return false
}
