## Last Mile — 백엔드

Go + Gin + PostgreSQL/PostGIS API 서버입니다. 전체 실행은 루트 `README.md`, Docker Compose는 `README.docker.md`를 참고하세요.

### 빠른 확인

- Swagger (기본): `http://localhost:8081/swagger/index.html`
- DB 스키마(단일 소스): 루트 `db/postgres_schema.sql`

### 환경 변수

- 권장: **리포 루트** `.env` 하나만 사용
- 로컬에서 백엔드만 따로 띄울 때:

```bash
cd last-mile-backend
go run .
```

`DATABASE_URL`, `JWT_REFRESH_SECRET`, `NAVER_CLIENT_ID/SECRET` 등은 루트 `.env.example`를 참고하세요.

### 개발/품질 스크립트

- `scripts/fmt_and_vet.sh`: `gofmt`, `go vet`, (선택) `golangci-lint`

### 디렉터리 트리 (핵심)

문서에는 **핵심 구조만** 적어두고, `raw/`, `data/`, `var/` 같은 대용량/실험/산출물 폴더는 생략합니다.

```text
last-mile-backend/
├── go.mod
├── main.go
├── cmd/
├── core/
│   ├── jwt.go
│   └── middleware.go
├── docs/
│   ├── docs.go
│   └── swagger.yaml
├── etl/
│   ├── collector.go
│   ├── handler.go
│   └── service.go
├── navigation/
│   ├── engine.go
│   ├── engine_test.go
│   ├── handler.go
│   └── service.go
├── spatial/
│   ├── handler.go
│   ├── repository.go
│   └── service.go
├── users/
│   ├── handler.go
│   ├── repository.go
│   └── service.go
└── scripts/
    ├── fmt_and_vet.sh
    └── sql/
```

### 주요 디렉터리

- `main.go`: 서버 엔트리/라우팅 설정
- `core/`: JWT, 미들웨어
- `users/`: 인증/유저/선호도
- `navigation/`: 경로 탐색(엔진/서비스/핸들러)
- `spatial/`: 장소 검색, 게이트웨이(제보), 그래프 컨텍스트 등 공간 도메인
- `etl/`: 데이터 수집/적재 관련
- `docs/`: Swagger 산출물

### API 개요(요약)

정확한 스펙은 Swagger를 기준으로 보시면 됩니다. 큰 분류는 아래와 같습니다.

- `GET/POST /api/v1/users/*`: 회원가입/로그인/프로필/선호도
- `POST /api/v1/navigation/route`: 경로 탐색
- `GET/POST /api/v1/spatial/*`: 장소 검색, 그래프 컨텍스트, 게이트웨이 제보/처리

