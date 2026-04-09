package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "last_mile_backend/docs"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq" // PostgreSQL 드라이버

	"last_mile_backend/core"
	"last_mile_backend/etl"
	"last_mile_backend/navigation"
	"last_mile_backend/observability"
	"last_mile_backend/spatial"
	"last_mile_backend/sysinfo"
	"last_mile_backend/users"
)

func main() {
	// 리포 루트 `.env` 우선 + `last-mile-backend/.env`로 덮어쓰기 (cwd 가 백엔드일 때만 루트 로드)
	if wd, err := os.Getwd(); err == nil {
		if filepath.Base(wd) == "last-mile-backend" {
			_ = godotenv.Load(filepath.Clean(filepath.Join(wd, "..", ".env")))
		}
	}
	_ = godotenv.Load(".env")
	// ── 1. 환경 변수 및 설정 로드 ──────────────────────────────
	// 운영 환경에서는 os.Getenv 사용, 개발 시에는 .env 파일 활용 권장
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:pass@localhost:5432/lastmile?sslmode=disable"
	}
	jwtSecret := []byte(os.Getenv("JWT_REFRESH_SECRET"))
	if len(jwtSecret) < 32 {
		log.Fatal("JWT_REFRESH_SECRET이 설정되지 않았거나 너무 짧습니다.")
	}

	// ── 2. 데이터베이스 연결 (sqlx) ─────────────────────────────
	db, err := sqlx.Connect("postgres", dbURL)
	if err != nil {
		log.Fatalf("DB 연결 실패: %v", err)
	}
	defer db.Close()
	configureDBPool(db)

	// ── 3. 보안 매니저 초기화 (JWT/RSA) ──────────────────────────
	// 비대칭키(RS256)를 사용하는 JWT Manager 생성
	jwtManager, err := core.NewJWTManagerWithGeneratedKey(jwtSecret)
	if err != nil {
		log.Fatalf("JWT 매니저 초기화 실패: %v", err)
	}

	// ── 4. 도메인별 Repository / Service / Handler 조립 (DI) ───

	// [Spatial 도메인]
	spatialRepo := spatial.NewPostgresRepository(db)
	naverClient, _ := spatial.NewNaverSearchClient() // 환경변수 기반
	spatialSvc := spatial.NewSpatialService(spatialRepo, naverClient)
	spatialHandler := spatial.NewSpatialHandler(spatialSvc)

	// [Navigation 도메인]
	// 엔진이 Spatial Repository를 직접 참조하여 지도를 읽음
	navSvc := navigation.NewNavigationService(spatialRepo)
	navHandler := navigation.NewNavigationHandler(navSvc)

	// [Users 도메인]
	usersRepo := users.NewPostgresUserRepository(db)
	usersSvc := users.NewUserService(usersRepo, jwtManager)
	usersHandler := users.NewUserHandler(usersSvc, jwtManager)

	// [ETL 도메인]
	// 운영 환경: etl.NewFileCollector(etl.FileCollectorConfig{...}) 로 교체
	etlCollector := etl.NewMockCollector()
	etlSvc := etl.NewETLService(etlCollector, db)
	etlHandler := etl.NewETLHandler(etlSvc)

	// ── 5. Gin 엔진 설정 및 라우팅 ───────────────────────────────
	r := gin.Default()
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	// 글로벌 미들웨어 (CORS, Recovery 등)
	r.Use(cors.New(cors.Config{
		AllowOrigins: corsAllowOrigins(),
		AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Authorization", "Content-Type"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))
	r.Use(gin.Recovery())
	r.Use(observability.Middleware())

	// API 그룹 설정
	apiV1 := r.Group("/api/v1")
	{
		// 배포·프록시 확인용 (인증 없음). 200이면 요청이 이 바이너리까지 도달한 것.
		apiV1.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})

		// 각 핸들러에게 라우터 그룹 전달하여 경로 등록
		usersHandler.RegisterRoutes(apiV1, jwtManager)

		// Spatial & Navigation 등록 (기존 코드가 ServeMux 기반이면 Gin에 맞춰 소폭 수정 필요)
		// 아래는 Gin 방식에 맞춘 예시 인터페이스
		spatialHandler.RegisterRoutes(apiV1, jwtManager)
		navHandler.RegisterRoutes(apiV1)
		etlHandler.RegisterRoutes(apiV1, jwtManager)
		sysinfo.RegisterRoutes(apiV1, jwtManager)
		observability.RegisterRoutes(apiV1, jwtManager)
	}

	// ── 6. 서버 실행 ───────────────────────────────────────────
	server := &http.Server{
		Addr:         ":8080",
		Handler:      r,
		ReadTimeout:  30 * time.Second, // 본문 수신·느린 클라이언트 여유
		WriteTimeout: 60 * time.Second, // 길찾기 최대 허용 시간
	}

	log.Println("🚀 Last Mile Backend Server started on :8080")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("서버 실행 실패: %v", err)
	}
}

func corsAllowOrigins() []string {
	raw := strings.TrimSpace(os.Getenv("CORS_ALLOW_ORIGINS"))
	if raw == "" {
		return []string{
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"https://lastmilefe.njinu.kr",
			"http://lastmilefe.njinu.kr",
		}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"https://lastmilefe.njinu.kr",
			"http://lastmilefe.njinu.kr",
		}
	}
	return out
}

func configureDBPool(db *sqlx.DB) {
	maxOpen := envInt("DB_MAX_OPEN_CONNS", 25)
	maxIdle := envInt("DB_MAX_IDLE_CONNS", 5)
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(envDuration("DB_CONN_MAX_LIFETIME", time.Hour))
}

func envInt(key string, def int) int {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return def
	}
	return v
}

func envDuration(key string, def time.Duration) time.Duration {
	s := strings.TrimSpace(os.Getenv(key))
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return def
	}
	return d
}
