# Last Mile — 백엔드

Go + Gin + PostgreSQL/PostGIS. 전체 개요·실행 방법은 **리포지토리 루트 `README.md`**, 도커는 **리포지토리 루트 `README.docker.md`** 를 참고합니다.

## 환경 변수

권장: 리포지토리 **루트** `.env` 한 곳에 정의. `go run` 시 `last-mile-backend` 디렉터리에서 실행하면 `main.go` 가 루트 `.env` 를 자동으로 읽은 뒤, 필요 시 이 디렉터리의 `.env` 로 덮어씁니다.

## 스크립트

- `scripts/fmt_and_vet.sh` — `gofmt`, `go vet`, (선택) `golangci-lint`
- 시드·데이터: `scripts/` 및 `raw/README.md`

---

## 백엔드(Go) 문서

- 실행/도커는 리포지토리 루트 `README.docker.md` 참고
- API 사용은 Swagger: `http://localhost:8081/swagger/index.html` (Docker/기본 포트 기준)
- 환경 변수는 리포 루트 **`.env.example`** / **`.env`** 기준(통합). 로컬에서만 덮어쓸 때 `last-mile-backend/.env` 사용 가능

---

### 디렉토리 개요

last-mile-backend
├── core
│   ├── jwt.go ✅
│   └── middleware.go ✅
├── db
│   └── (DDL은 리포 루트 `db/postgres_schema.sql` — Docker init·단일 소스)
├── docs
│   ├── docs.go
│   ├── swagger.json
│   └── swagger.yaml
├── etl
│   ├── collector.go ✅
│   ├── handler.go ✅
│   └── service.go ✅
├── go.mod
├── go.sum
├── .env (선택, 루트 `.env` 보조)
├── main.go ✅
├── navigation
│   ├── engine.go ✅
│   ├── handler.go ✅
│   └── service.go ✅
├── spatial
│   ├── handler.go ✅
│   ├── repository.go ✅
│   └── service.go ✅
└── users
    ├── handler.go ✅
    ├── repository.go ✅
    └── service.go ✅

8 directories, 22 files

---
# Main.go

## Role
- 애플리케이션 Entry Point
- DB, JWT, 각 도메인(users, spatial, navigation) 초기화 및 서버 실행

## Architecture
```
Repository → Service → Handler → Router
```
- 각 도메인별 Layered Architecture 적용
- Dependency Injection 방식으로 구성

## Initialization Flow
```
1. 환경 변수 로드
2. DB 연결 (PostgreSQL)
3. JWT Manager 생성
4. 도메인별 컴포넌트 생성 (Repo → Service → Handler)
5. 라우터(Gin) 설정 및 미들웨어 적용
6. API 라우트 등록 (/api/v1)
7. 서버 실행 (기본 :8080 바이너리 내부; Docker 호스트 매핑은 보통 :8081)
```

## Domains
- users: 사용자 관리 + 인증(JWT)
- spatial: 위치 검색 + 외부 API 연동
- navigation: 경로 탐색 (spatial 데이터 활용)

## API Structure
```
/api/v1
 ├── /users
 ├── /spatial
 │    ├── /search
 │    └── /gateways/:id/status (Admin)
 └── /navigation
      └── /route
```

## Middleware
- CORS
- Recovery
- AuthMiddleware (JWT 인증)
- AdminMiddleware (관리자 권한)

---
# core/jwt.go

## Role
- JWT 발급 및 검증 담당 (인증 시스템 핵심)

## Token Strategy
```
Access Token  : RS256 (비대칭, 공개키 검증)
Refresh Token : HS256 (대칭, 서버 내부 검증)
```

## Key Features
- Access Token → 사용자 정보 포함 (userID, email, role)
- Refresh Token → 최소 정보 (userID)
- Token 만료 관리 (Access: 15분, Refresh: 7일)
- Refresh Token은 DB 기반 2차 검증 (Rotation 구조)

## Core Functions
```
IssueAccessToken(userID, email, role)
→ Access Token 발급

IssueRefreshToken(userID)
→ Refresh Token 발급

VerifyAccessToken(token)
→ Access Token 검증 + Claims 추출

VerifyRefreshToken(token)
→ Refresh Token 검증 (userID 반환)

HashToken(token)
→ Refresh Token 해싱 (DB 저장용)
```

## Security
- 알고리즘 강제 지정 (RS256 / HS256) → 혼용 공격 방지
- exp / iat / iss 자동 검증
- Refresh Token은 해시로 저장 (탈취 대비)

## Claims Structure
```
sub   : userID
email : 사용자 이메일
role  : user | admin
iss   : 발급자 (last-mile-api)
exp   : 만료 시간
```
## Notes

- Access Token → 인증/인가에 사용
- Refresh Token → 재발급용 (DB 상태와 함께 검증)
- 개발 환경에서는 RSA 키 자동 생성 (운영에서는 금지)

---
# core/middleware.go

## Role
- JWT 기반 인증 및 권한 검증 미들웨어

## Middleware Structure
```
AuthMiddleware  → 인증 (JWT 검증)
AdminMiddleware → 인가 (관리자 권한 확인)
```
## Core Flow
```
Request
 → Authorization Header 확인
 → Bearer Token 추출
 → JWT 검증 (VerifyAccessToken)
 → Claims를 Context에 저장
 → Handler 실행
Core Functions
```

## AuthMiddleware(jwtManager)
```
→ JWT 검증 후 ctx에 Claims 주입

AdminMiddleware()
→ role == "admin" 검증

GetClaims(ctx)
→ Handler에서 JWTClaims 추출
```

## Context Usage
```
claims, ok := core.GetClaims(ctx)
```
- Handler에서 사용자 정보 접근 방식

## Authorization Rule
- 인증 실패 → 401 Unauthorized
- 권한 부족 → 403 Forbidden

## Notes
- AdminMiddleware는 반드시 AuthMiddleware 이후 사용
- JWTClaims는 Gin Context에 저장되어 요청 전반에서 공유됨

---
# DB 스키마 (`db/postgres_schema.sql`, 리포지토리 루트)

## Role
- 서비스 전체 데이터 구조 정의 (PostgreSQL + PostGIS). Docker DB 이미지 빌드 시 이 파일이 `initdb`에 포함됩니다.

## Core Domains (DB 기준)
```
Graph (경로)
- nodes
- edges

User/Auth
- users
- refresh_tokens
- user_preferences

Spatial Data
- gateways
- areas
```

## Graph (경로 탐색 핵심)
### nodes
- 좌표 기반 노드 (위치 포인트)
- PostGIS Point 사용
- is_active로 활성 관리

### edges
- 노드 간 연결 (그래프)
- 거리 + 경로 속성 포함
```
속성:
- distance_meters
- has_stair
- slope_grade
- light_density
- cctv_density
- is_main_road
- is_in_park
```
-> 경로 최적화 알고리즘의 핵심 데이터

## Users & Auth
### users
- 사용자 계정 정보
- role 기반 권한 (user / admin)
- soft delete 지원

### refresh_tokens
- Refresh Token 저장 (해시 기반)
- 만료 + revoke 관리

### user_preferences
- 사용자 경로 선호도
```
예:
- 계단 회피
- 경사 회피
- 안전 우선
```
-> 개인화 경로 추천에 사용

## Spatial (지도 데이터)
### gateways
- 사용자 제보 기반 위치 데이터
- 상태 관리 (pending / reviewed 등)
- 관리자 승인 구조

### areas
- 영역 정보 (Polygon)
- 장애물 (MultiPolygon)

## Key Features
- PostGIS 기반 공간 데이터 처리
- Graph 구조 (nodes + edges)로 경로 탐색
- 사용자 선호 기반 경로 최적화
- Refresh Token Rotation 구조 지원

## Indexing
- 공간 검색 최적화 (GIST index)
- 이메일 조회 최적화
- Refresh Token 조회 최적화

---
# .env

## Environment Variables
- DATABASE_URL: PostgreSQL 연결 문자열
- JWT_REFRESH_SECRET: JWT Refresh Token 서명 키
- NAVER_CLIENT_ID: 네이버 API 인증 ID
- NAVER_CLIENT_SECRET: 네이버 API 인증 Secret

---
# users/service.go

## Role
- 사용자 인증 및 계정 관련 비즈니스 로직 처리
- JWT 기반 인증 흐름 관리
- 사용자 상태 및 개인화 설정 관리

## Core Responsibilities

### Authentication
- 회원가입 (SignUp)
- 로그인 (Login)
- 토큰 갱신 (Refresh Token Rotation)

### User Management
- 사용자 정보 조회 (GetMe)
- 회원 탈퇴 (Soft Delete + 익명화)

### Personalization
- 사용자 경로 선호도 관리 (user_preferences)

## key function

### 1. SignUp
- **설명**: 사용자 가입 → 비밀번호 해싱 → DB 저장 → 기본 preferences 생성 → 토큰 발급
- **입력**: SignUpRequest { Email, Password, UserType }
- **출력**: SignUpResponse { User, Tokens }
- **보안 특이점**: 
  - bcrypt cost 12
  - 비밀번호 복잡성 검증 (대/소문자, 숫자, 특수문자, 최소 8자)

### 2. Login
- **설명**: 이메일/비밀번호 검증 → Access/Refresh Token 발급
- **입력**: LoginRequest { Email, Password }
- **출력**: TokenPair { AccessToken, RefreshToken, ExpiresAt }
- **보안 특이점**:
  - Timing Attack 방어 (더미 해시 사용)
  - 이메일 존재 여부 응답 시간 동일하게 유지

### 3. RefreshTokens
- **설명**: 유효한 Refresh Token으로 새 토큰 발급 (Token Rotation)
- **입력**: refreshToken string
- **출력**: TokenPair
- **보안 특이점**:
  - 기존 Refresh Token 즉시 무효화
  - 재사용 공격 탐지 → 모든 토큰 무효화

### 4. GetMe
- **설명**: 현재 사용자 프로필 + preferences 조회
- **입력**: userID string
- **출력**: UserProfileResponse { User, Preferences }

### 5. UpdatePreferences
- **설명**: 사용자 경로 선호도 부분 업데이트
- **입력**: UpdatePreferencesRequest { StairAvoidance, SlopeAvoidance, ... }
- **출력**: UserPreferences

### 6. DeleteMe
- **설명**: 회원 탈퇴 → Soft Delete + 개인정보 익명화 + 토큰 무효화
- **입력**: userID string
- **출력**: error

## Key Flows

### SignUp
```
비밀번호 검증
→ bcrypt 해싱
→ 사용자 생성
→ 기본 가중치 생성 (0 초기화)
→ Access / Refresh Token 발급
```

### Login
```
사용자 조회
→ bcrypt 비교 (항상 수행, Timing Attack 방어)
→ 토큰 발급
```

### Refresh Token (Rotation)
```
JWT 검증
→ DB 검증 (해시 기반)
→ 기존 토큰 revoke
→ 새로운 토큰 발급
```

### Update Preferences
```
기존 값 조회
→ 변경된 필드만 덮어쓰기 (PATCH)
→ DB 업데이트
```

### Delete User
```
Soft Delete
→ PII 익명화
→ 모든 Refresh Token 무효화
```

## Security Design

### Timing Attack 방어
- 사용자 미존재 시에도 bcrypt 비교 수행

### Token Rotation
- Refresh Token 재사용 방지
- 재사용 감지 시 전체 토큰 무효화

### Password Policy
- 최소 8자
- 대문자 / 소문자 / 숫자 / 특수문자 포함

### Token Storage
- Refresh Token 원문 미저장 (해시 저장)

## Dependencies

### UserRepository
- 사용자 및 토큰 DB 처리

### JWTManager
- Access / Refresh Token 발급 및 검증

## Key Insight
- 인증 로직 + 사용자 상태 + 개인화 설정이 강하게 결합된 구조
- 이후 navigation에서 사용자 가중치를 활용하여 경로 계산

---
# users/handler/go

## Role
Users 도메인의 HTTP 요청을 처리하는 핸들러.  
- HTTP 바인딩, 상태 코드, 응답 포맷 관리
- 인증 처리 필요 시 AuthMiddleware 연동
- 비즈니스 로직은 UserService에 위임

## Architecture
- `UserHandler` 구조체: `UserService`와 `*core.JWTManager` 의존
- Gin Router Group 기반 라우팅
  - 인증 불필요: `/signup`, `/login`, `/refresh`
  - 인증 필요: `/me`, `/me/preferences`, `/me` (DELETE)
- 공통 에러 매핑: `mapError()`로 도메인 에러 → HTTP 상태 코드 변환

## Key Functions
- `SignUp(ctx *gin.Context)`: 회원가입, 기본 가중치 초기화, 토큰 발급
- `Login(ctx *gin.Context)`: 이메일/비밀번호 인증, 토큰 발급
- `Refresh(ctx *gin.Context)`: Refresh Token으로 새 토큰 발급
- `GetMe(ctx *gin.Context)`: 내 프로필 조회 및 가중치 반환
- `UpdatePreferences(ctx *gin.Context)`: 가중치 설정 부분 업데이트
- `DeleteMe(ctx *gin.Context)`: PII 익명화, 모든 Refresh Token 파기, 회원 탈퇴
- `errorResp(msg string)`: 공통 에러 응답 구조체 생성
- `mapError(err error)`: 도메인 에러를 HTTP 상태 코드로 매핑

---
# users/repository.go

## Role
Users 도메인의 데이터 접근 레이어(Repository).  
- PostgreSQL 기반 CRUD 및 쿼리 수행
- Service 계층에서 DB 접근을 캡슐화
- PII 익명화 및 Soft Delete, Refresh Token 관리 담당

## Architecture
- `UserRepository` 인터페이스: 계정, 가중치, Refresh Token 접근 계약 정의 (DIP 준수)
- `PostgresUserRepository` 구조체: `*sqlx.DB` 주입, 인터페이스 구현
- SQL Injection 방지: `$N` 바인딩 변수 사용
- Soft Delete: `deleted_at` + PII 익명화
- 트랜잭션 관리: 계정 삭제 시 users + refresh_tokens 동시 처리

## Key Functions
### 사용자 계정
- `CreateUser(ctx, u *User) (*User, error)`: 새 사용자 생성, 이메일 중복 시 ErrEmailAlreadyExists
- `GetUserByEmail(ctx, email string) (*User, error)`: 로그인용 조회, password_hash 포함
- `GetUserByID(ctx, id string) (*User, error)`: 프로필 조회, password_hash 제외
- `SoftDeleteUser(ctx, id string) error`: PII 익명화, deleted_at 기록, 모든 Refresh Token 즉시 무효화

### 가중치 설정 (user_preferences)
- `CreatePreferences(ctx, prefs *UserPreferences) error`: 기본 가중치 생성 (가입 시)
- `GetPreferences(ctx, userID string) (*UserPreferences, error)`: 사용자 가중치 조회
- `UpdatePreferences(ctx, prefs *UserPreferences) error`: PATCH/UPSERT 방식으로 가중치 업데이트

### Refresh Token
- `SaveRefreshToken(ctx, rt *RefreshToken) error`: 새 Refresh Token 저장
- `GetRefreshToken(ctx, tokenHash string) (*RefreshToken, error)`: 유효한 Refresh Token 조회
- `RevokeRefreshToken(ctx, tokenHash string) error`: 단일 토큰 무효화
- `RevokeAllUserTokens(ctx, userID string) error`: 특정 사용자 모든 토큰 무효화

### 에러 처리
- Sentinel Errors: `ErrEmailAlreadyExists`, `ErrUserNotFound`, `ErrPreferencesNotFound`, `ErrTokenInvalid`
- PostgreSQL UNIQUE 제약 위반 감지: `isUniqueViolation(err error) bool`

---
# Navigation/Service.go

## Role
- Navigation 도메인의 핵심 비즈니스 로직
- HTTP 요청을 받아 Spatial Repository에서 그래프를 로드하고, Engine을 호출하여 경로 탐색
- 사용자 맞춤 가중치를 반영하여 최단/균형/안전 경로 반환
- 개발 모드에서는 Spatial Repository 미구현 시 하드코딩 테스트 그래프 사용 가능

## Key Concepts
```
SpatialRepository → NavigationService → Engine (FindAllRoutes)
```
- Repository 인터페이스(DIP 원칙)에 의존, DB 구현 세부사항 몰라도 됨
- Graph 구조 기반 경로 탐색
- 사용자 선호 가중치(UserWeights) 반영
- 입력 유효성 검사 및 응답 변환 포함

## Key Functions

### `NewNavigationService(repo SpatialRepository) *NavigationService`
- NavigationService 생성자
- SpatialRepository 의존성 주입
- BBox 패딩, 개발 모드 설정 가능

### `GetRoutes(ctx context.Context, req RouteRequest) (*RouteResponse, error)`
- NavigationService 핵심 진입점
- 흐름:
  1. 요청 유효성 검사
  2. 탐색 범위(BBox) 계산
  3. Spatial Repository에서 그래프 로드 (실패 시 개발 모드 폴백)
  4. 출발/도착 좌표 → 최근접 노드 매핑
  5. Engine 호출 → Shortest / Balanced / Safe 경로 탐색
  6. RouteBundle → RouteResponse 변환 및 반환

### `validateRequest(req RouteRequest) error`
- RouteRequest 유효성 검사
  - 위경도 범위(대한민국) 체크
  - 출발지 ≠ 도착지
  - 사용자 가중치 범위(0~3) 체크

### `calcBBox(origin, dest Coordinate, padding float64) (minLat, minLng, maxLat, maxLng float64)`
- 출발지/도착지 기준 탐색 범위 계산
- padding 적용으로 경계 근처 노드 포함

### `loadFakeGraphContext() *Graph`
- 개발/테스트용 하드코딩 그래프 반환
- Spatial Repository 미구현 상태에서 폴백용
- 서울 마포구 홍대 인근 예시 노드/엣지 포함

### `findNearestNodeInGraph(lat, lng float64, g *Graph) string`
- 그래프 내에서 주어진 좌표에 가장 가까운 노드 ID 반환
- 개발 모드용 폴백
- 시간복잡도: O(N), 수천 노드까지 충분히 빠름

### `nodesToCoordinates(nodes []*Node) []Coordinate`
- Node 배열 → Coordinate 배열 변환
- 클라이언트 Polyline 렌더링용

### `routeResultToDetail(result *RouteResult) *RouteDetail`
- RouteResult → RouteDetail 변환
- 클라이언트 응답용

### `buildSummary(result *RouteResult) string`
- RouteResult를 사람이 읽기 쉬운 문자열 요약
- 총 거리, 우회율, 경유지 개수 포함

---
# Navigation/Engine.go

## Role
- Last Mile 프로젝트 핵심 경로 탐색 엔진
- 사용자 가중치(UserWeights)를 반영한 경로 비용 계산
- 다익스트라 기반 최적 경로 탐색
- 공원/광장 내부 직선 경로 지원 및 안전 우선 경로 제공
- 병렬 계산과 고루틴으로 성능 최적화

## Architecture
```
Graph → Edge Cost Computation → Dijkstra Engine → RouteResult
```
- Graph: Node + Edge 기반 메모리 해시 테이블
- Edge: 거리, 계단, 경사, 가로등/CCTV, 대로 여부, 공원 여부 등 특징 포함
- UserWeights: 사용자가 선택한 회피/선호 강도를 0~3으로 정의
- RouteResult: 경유 노드, 총 비용, 실제 거리, 우회율

## Key Functions

### Graph Builder
- `NewGraph() *Graph` : 빈 그래프 생성
- `AddNode(g *Graph, n *Node)` : 노드 추가
- `AddEdge(g *Graph, e *Edge)` : 간선 추가 (양방향)

### 비용 계산
- `intensityToCoefficient(level int) float64` : 강도 → 페널티 계수 변환
- `applyWeightsToEdge(e *Edge, w UserWeights) float64` : Edge에 사용자 가중치 적용 후 최종 비용 반환
- `computeAllEdgeCosts(g *Graph, w UserWeights)` : 모든 간선 비용을 goroutine 병렬 계산

### 기하 연산
- `haversineDistance(lat1,lng1,lat2,lng2 float64) float64` : 지구 곡률 기반 실제 거리
- `euclideanDistance(a, b *Node) float64` : 공원/광장 내부 직선 거리
- `parkTraversalCost(entry, exit *Node, w UserWeights, features EdgeFeatures) float64` : 공원 내부 비용 계산

### 다익스트라 기반 최적 경로
- `dijkstra(g *Graph, startID, endID string) ([]*Node,float64,float64,error)` : 핵심 알고리즘
- `reconstructPath(prev map[string]string, nodes map[string]*Node, startID,endID string) []*Node` : 경로 역추적
- `calcDetourIndex(path []*Node, totalDistance float64) float64` : 우회율 계산

### 공개 API
- `FindRoute(g *Graph, startID, endID string, weights UserWeights) (*RouteResult,error)` : 기본 경로 탐색
- `FindShortestRoute(g *Graph, startID, endID string) (*RouteResult,error)` : 최단 거리 경로
- `FindBalancedRoute(g *Graph, startID, endID string, weights UserWeights) (*RouteResult,error)` : 사용자 맞춤 균형 경로
- `FindSafeRoute(g *Graph, startID, endID string, baseWeights UserWeights) (*RouteResult,error)` : 안전 최우선 경로

### 배치 경로 탐색
- `RouteBundle` : 3종 경로(Shortest, Balanced, Safe) 묶음
- `FindAllRoutes(g *Graph, startID, endID string, weights UserWeights) (*RouteBundle,error)` : 3종 경로를 병렬 계산하여 반환

---
# Navigation/handler.go

## Role
- Last Mile 프로젝트 핵심 경로 탐색 및 HTTP 엔드포인트 제공
- 사용자 가중치(UserWeights)를 반영한 최적 경로 탐색
- 공원/광장 내부 직선 경로 지원 및 안전 우선 경로 제공
- 병렬 계산과 Go 루틴으로 성능 최적화
- 클라이언트 요청 수신 → Service 호출 → JSON 응답 반환
- 요청 유효성 검사, 에러 분류, 우회율/간선 안전 점수 조회 지원

## Architecture
```
Graph → Edge Cost Computation → Dijkstra Engine → RouteResult → NavigationService → NavigationHandler → JSON Response
```
- Graph: Node + Edge 기반 메모리 해시 테이블
- Edge: 거리, 계단, 경사, 가로등/CCTV, 대로 여부, 공원 여부 등 특징 포함
- UserWeights: 사용자가 선택한 회피/선호 강도를 0~3으로 정의
- RouteResult: 경유 노드, 총 비용, 실제 거리, 우회율
- NavigationService: 핵심 비즈니스 로직 수행 (Route 탐색, 우회율 계산, 안전 점수)
- NavigationHandler: HTTP 요청 처리 및 JSON 응답 반환
- apiResponse: 표준화된 JSON 응답 구조체

## Key Functions

### Graph Builder & 비용 계산
- `NewGraph() *Graph` : 빈 그래프 생성
- `AddNode(g *Graph, n *Node)` : 노드 추가
- `AddEdge(g *Graph, e *Edge)` : 간선 추가 (양방향)
- `intensityToCoefficient(level int) float64` : 강도 → 페널티 계수 변환
- `applyWeightsToEdge(e *Edge, w UserWeights) float64` : Edge에 사용자 가중치 적용 후 최종 비용 반환
- `computeAllEdgeCosts(g *Graph, w UserWeights)` : 모든 간선 비용을 goroutine 병렬 계산

### 기하 연산
- `haversineDistance(lat1,lng1,lat2,lng2 float64) float64` : 지구 곡률 기반 실제 거리
- `euclideanDistance(a, b *Node) float64` : 공원/광장 내부 직선 거리
- `parkTraversalCost(entry, exit *Node, w UserWeights, features EdgeFeatures) float64` : 공원 내부 비용 계산

### 다익스트라 기반 최적 경로
- `dijkstra(g *Graph, startID, endID string) ([]*Node,float64,float64,error)` : 핵심 알고리즘
- `reconstructPath(prev map[string]string, nodes map[string]*Node, startID,endID string) []*Node` : 경로 역추적
- `calcDetourIndex(path []*Node, totalDistance float64) float64` : 우회율 계산

### 공개 API
- `FindRoute(g *Graph, startID, endID string, weights UserWeights) (*RouteResult,error)` : 기본 경로 탐색
- `FindShortestRoute(g *Graph, startID, endID string) (*RouteResult,error)` : 최단 거리 경로
- `FindBalancedRoute(g *Graph, startID, endID string, weights UserWeights) (*RouteResult,error)` : 사용자 맞춤 균형 경로
- `FindSafeRoute(g *Graph, startID, endID string, baseWeights UserWeights) (*RouteResult,error)` : 안전 최우선 경로

### 배치 경로 탐색
- `RouteBundle` : 3종 경로(Shortest, Balanced, Safe) 묶음
- `FindAllRoutes(g *Graph, startID, endID string, weights UserWeights) (*RouteBundle,error)` : 3종 경로를 병렬 계산하여 반환

### Navigation HTTP Handler
- `NewNavigationHandler(service *NavigationService) *NavigationHandler` : 핸들러 생성
- `(h *NavigationHandler) RegisterRoutes(mux *http.ServeMux)` : 엔드포인트 등록
- `(h *NavigationHandler) HandleRoute(w http.ResponseWriter, r *http.Request)` : 경로 탐색 POST 엔드포인트
- `(h *NavigationHandler) HandleDetourIndex(w http.ResponseWriter, r *http.Request)` : 우회율 GET 엔드포인트
- `(h *NavigationHandler) HandleEdgeSafetyScore(w http.ResponseWriter, r *http.Request)` : 간선 안전 점수 GET 엔드포인트

### 공통 응답 & 에러 처리
- `writeJSON(w http.ResponseWriter, statusCode int, payload interface{})` : JSON 응답 작성
- `writeSuccess(w http.ResponseWriter, data interface{})` : 성공 응답 작성
- `writeError(w http.ResponseWriter, statusCode int, message string)` : 실패 응답 작성
- `classifyError(err error) int` : 에러 메시지 기반 HTTP 상태 코드 반환
- `sanitizeError(err error) string` : 민감 정보 제거 후 에러 메시지 반환
- `calcFakeSafetyScore(edgeID string) fakeSafetyScore` : 임시 간선 안전 점수 계산

---
# spatial/handler.go

## Role
- Spatial 도메인 HTTP 요청 처리 및 라우팅
- 공원, 지름길, 가시 그래프 등 공간 관련 데이터 조회 및 관리
- 관리자용 게이트웨이 승인/거부 기능 제공
- 외부 검색 API(Naver Local Search) 연동

## Architecture
- `SpatialHandler` 구조체 기반으로 HTTP 엔드포인트 구현
- DI 방식으로 `SpatialService` 주입
- `http.ServeMux`를 이용한 경로별 핸들러 등록
- 공통 응답 구조체(`apiResponse`)와 JSON 응답 유틸리티 제공
- 경로 파싱 및 메서드 분기 처리
- GET/POST/PATCH 메서드별 처리 분리

## Key Functions
- `RegisterRoutes(mux *http.ServeMux)` : 엔드포인트 등록
- `HandleGraphContext(w, r)` : BBox 내 노드/엣지 그래프 데이터 반환
- `HandleGateways(w, r)` : 지름길 제보 등록
- `HandleGatewayByID(w, r)` : 관리자용 제보 상태 변경 및 대기 목록 조회
- `HandleSearch(w, r)` : 장소 검색 (Naver Local Search API)
- `HandleAreas(w, r)` : 공원 geometry 및 visibility-graph 조회
- `writeSuccess(w, data)` / `writeError(w, code, msg)` : JSON 응답 작성
- `parseQueryFloat(r, key)` / `firstError(errs...)` / `classifyHTTPError(err)` : 공통 유틸리티

---
# Spatial Repository — Last Mile 프로젝트

## 역할
- `navigation.SpatialRepository` 인터페이스를 PostGIS + `sqlx`로 구현
- BBox 기반 노드/엣지 조회 → `navigation.Graph` 변환
- KNN 쿼리로 최근접 노드 탐색
- 게이트웨이 CRUD 및 노드 안전 점수 반영
- 구역(Area) 및 게이트웨이 데이터 조회

## 보안
- 모든 쿼리는 `$N` 바인딩 변수 사용 → SQL Injection 방지
- 사용자 입력값이 쿼리 문자열에 직접 삽입되지 않음

## 주요 상수
| 상수 | 설명 |
|------|------|
| `defaultSearchRadiusMeters` | 최근접 노드 탐색 반경 (500m) |
| `metersPerDegree` | 도 → 미터 변환 근사값 (위도 1도 ≈ 111,320m) |
| `queryTimeout` | DB 쿼리 타임아웃 (10초) |
| `maxNodes` / `maxEdges` | LoadGraphContext 최대 노드/엣지 수 제한 |

## 구조체
- `PostgresRepository` : `navigation.SpatialRepository` 구현체, `sqlx.DB` 래핑
- 내부 Row 구조체 (`nodeRow`, `edgeRow`) : DB 스캔용, `navigation` 구조체와 분리

## 핵심 메서드

### Graph 관련
- `LoadGraphContext(ctx, minLat, minLng, maxLat, maxLng)`  
  BBox 내 노드/엣지 조회 → `navigation.Graph` 반환  
  - `loadNodes` : BBox 내 활성 노드 조회, LIMIT `maxNodes`
  - `loadEdges` : BBox 내 활성 엣지 조회, 양 끝점 모두 BBox 내, LIMIT `maxEdges`

- `FindNearestNodeID(ctx, lat, lng, *Graph)`  
  주어진 좌표에서 가장 가까운 활성 노드 ID 반환  
  - `ST_DWithin` + `ST_Distance` 사용, GIST 인덱스 활용  
  - 노드 미발견 시 반경 2배로 재시도 (`findNearestWithExpandedRadius`)

### 게이트웨이 관련
- `CreateGateway(ctx, *Gateway)` : 새 게이트웨이 생성, DB 반환값(ID, 생성시간) 포함
- `UpdateGatewayStatus(ctx, id, status, remarks)` : 상태 업데이트
- `GetGatewayByID(ctx, id)` : 특정 게이트웨이 조회
- `ListPendingGateways(ctx)` : 승인 대기 중 게이트웨이 목록 조회

### 노드/지역 관련
- `UpdateNodeSafetyScore(ctx, nodeID, score)` : ETL 계산 안전 점수 반영
- `GetAreaGeometry(ctx, areaID)` : 구역(Area) 데이터 조회 (Boundary, Obstacles, Gateways 포함, 현재 기본값 반환)

## 유효성 검사
- `validateBBox(minLat, minLng, maxLat, maxLng)` : BBox 논리적/범위 검사
- `validateCoordinate(lat, lng)` : 단일 좌표 검사

## 디버그 헬퍼
- `countEdges(*Graph)` : 총 방향성 엣지 수 카운트 (로깅용)

## 성능 & 보안 포인트
- PostGIS 인덱스(GIST) 활용 → BBox 및 KNN 쿼리 최적화
- LIMIT, 쿼리 타임아웃으로 서버 과부하 방지
- 바인딩 변수만 사용 → SQL Injection 원천 차단
- Dangling edge 방지: 노드 존재 여부 이중 검증

---
# spatial/service.go

## Role
- Repository를 호출해 공간 데이터를 가져오고 가공
- 사용자 제보(게이트웨이) 처리 및 관리자 승인 흐름 관리
- 네이버 지명 검색 API 클라이언트 호출
- 공원 내부 가시 그래프(Visibility Graph) 계산

## Architecture
- SpatialService 구조체: repo(SpatialServiceRepository), naverClient(NaverSearchClient)
- Repository 계층: GatewayRepository, AreaRepository, navigation.SpatialRepository 통합
- API 클라이언트: NaverSearchClient
- 도메인 모델: Gateway, AreaGeometry, Coordinate, GraphContextResponse, VisibilityGraphResponse

## Key Functions
- NewSpatialService(repo, naverClient) → *SpatialService
- GetGraphContext(ctx, minLat, minLng, maxLat, maxLng) → *GraphContextResponse
- CreateGateway(ctx, CreateGatewayRequest, reporterID) → *Gateway
- UpdateGatewayStatus(ctx, gatewayID, GatewayStatusUpdateRequest, adminID) → error
- ListPendingGateways(ctx) → []*Gateway
- SearchPlace(ctx, query) → *PlaceSearchResponse
- GetAreaGeometry(ctx, areaID) → *AreaGeometry
- GetVisibilityGraph(ctx, areaID, VisibilityGraphRequest) → *VisibilityGraphResponse

---
# etl/collector.go

## Role
- Last Mile 프로젝트의 **ETL 데이터 수집 레이어**
- 다양한 외부 데이터 소스를 파싱하여 **RawData 형태로 통합**
- 안전 관련 요소(계단, 가로등, CCTV, 경사도 등)를 정규화된 구조로 제공
- 파일 기반 수집 + 테스트용 Mock 수집 지원
- GPX 보행 기록을 분석하여 **신규 경로 후보(Edge)** 생성

---

## Architecture
- `Collector` 인터페이스: 데이터 수집 추상화 (DIP 준수)
- `FileCollector`: 실제 운영용 파일 기반 수집기 (GeoJSON, CSV, JSON)
- `MockCollector`: 테스트용 고정 데이터 제공

- 데이터 흐름:
```
External Files → Parser Functions → []RawData → (후속 ETL/Graph 단계)
```

- 지원 데이터 소스:
  - GeoJSON: 계단 (OSM)
  - CSV: 가로등 / 보안등 / CCTV
  - JSON: 경사도 (Shapefile 대체)
  - GPX: 사용자 보행 기록

- 핵심 설계 특징:
  - **Schema Normalization**: 모든 소스를 `RawData`로 통일
  - **유연한 CSV 파싱**: 다양한 컬럼명 대응 (동적 매핑)
  - **Fault Tolerance**: 개별 소스 실패 시 로그만 남기고 계속 진행
  - **확장성**: 새로운 데이터 소스 쉽게 추가 가능

---

## Key Functions

### 데이터 수집 (Collector)
- `FetchSafetyData(ctx)`  
  - 모든 데이터 소스를 순차적으로 수집 후 병합
  - 일부 실패 허용 (로그 처리 후 continue)
  - 최종 `[]RawData` 반환

---

### 계단 (GeoJSON)
- `ParseStairsGeoJSON(filePath)`  
  - OSM GeoJSON 파싱
  - 좌표: `[lng, lat] → (lat, lng)` 변환
  - 핸드레일/조명 여부 기반 위험도(weight) 계산

---

### 가로등 / 보안등 (CSV)
- `ParseStreetlightsCSV(streetlightCSV, securityLightCSV)`  
  - 두 CSV를 통합 파싱

- `parseCSVFile(path, lightType)`  
  - CSV → RawData 변환
  - 조도(lux) 기반 weight 계산 (`lux / 1000`)
  - 다양한 컬럼명 대응 (`위도`, `LAT`, `lat` 등)

---

### CCTV (CSV 필터링)
- `ParseCCTVsCSV(securityLightCSV)`  
  - 보안등 CSV에서 CCTV 포함 행 필터링
  - 문자열 기반 탐지 (`cctv`, `카메라`)
  - 기본 weight = 0.8

---

### 경사도 (JSON)
- `ParseSlopeJSON(filePath)`  
  - slope_deg 기반 weight 계산
    - 0° → 1.0 (안전)
    - 30° 이상 → 0.1 (위험)
  - Shapefile 대신 JSON 사용 (Go 생태계 한계 대응)

---

### GPX (보행 기록)
- `ParseGPX(data)`  
  - GPX XML → `[]GPXPoint` 변환

- `MapMatchGPX(points)`  
  - 연속 포인트 거리 계산
  - 100m 이상 구간 → 새로운 경로 후보 생성
  - 총 이동 거리 + `NewEdgeCandidate` 반환

---

### 유틸리티
- `haversineM(...)` : 두 좌표 간 거리 계산 (미터)
- `buildColIndex(headers)` : CSV 컬럼 → 인덱스 매핑
- `getColFloat(...)` : 다양한 컬럼명에서 float 추출
- `getCol(...)` : 다양한 컬럼명에서 string 추출
- `toFloat(v)` : interface → float64 변환

---

## 핵심 데이터 구조
- `RawData`  
  - 모든 외부 데이터를 통합하는 표준 포맷
  - `SourceType`, `Lat/Lng`, `Weight`, `Meta`

- `GPXPoint`  
  - 보행 트랙 포인트 (위치 + 고도 + 시간)

- `NewEdgeCandidate`  
  - GPX 기반 신규 경로 후보 (Graph 확장용)

---
# etl/handler.go

## Role
- ETL 도메인의 **HTTP 인터페이스 레이어 (Controller)**
- 클라이언트/관리자 요청을 받아 **ETLService로 위임**
- 데이터 동기화, 로그 조회, GPX 분석, 피드백 수집 등 API 제공
- 입력 검증 및 HTTP 응답 변환 담당 (thin controller)

---

## Architecture
- `ETLHandler` 구조체: `*ETLService` 의존성 주입
- `gin` 기반 REST API 핸들러

- 요청 흐름:
```
HTTP Request → ETLHandler → ETLService → (Collector / Repository / Engine)
```

- 라우팅 구조:
  - `/internal/etl/*` → 관리자용 ETL API
  - `/spatial/gpx/*` → GPX 분석 API
  - `/navigation/*` → 사용자 피드백 API

- 핵심 설계 특징:
  - **Thin Controller**: 비즈니스 로직은 Service에 위임
  - **입력 검증 책임 분리**: Handler에서 1차 validation 수행
  - **에러 → HTTP 상태코드 매핑**
  - **멀티파트/JSON 처리 분리**

---

## Key Functions

### 라우팅
- `RegisterRoutes(r *gin.RouterGroup)`
  - ETL 관련 모든 엔드포인트 등록
  - internal / public API 분리

---

### 안전 데이터 동기화 (Admin)
- `UpsertSafetyData(c *gin.Context)`
  - `region_code` + 파일 경로(Query) 입력
  - `SyncConfig` 생성 후 Service 호출
  - 공공 데이터 → DB Upsert 트리거

---

### ETL 로그 조회 (Admin)
- `GetEtlLogs(c *gin.Context)`
  - ETL 실행 로그 조회
  - 성공/실패 및 데이터 변경 이력 반환

---

### 만료 데이터 삭제 (Admin)
- `DeleteOutdated(c *gin.Context)`
  - Query `days` 기반 삭제 (기본 180일, 최소 30일)
  - 오래된 안전 데이터 정리 (데이터 라이프사이클 관리)

---

### GPX 업로드 및 분석
- `UploadGPX(c *gin.Context)`
  - multipart/form-data 파일 업로드 처리
  - `.gpx` 확장자 검증
  - 파일 크기 제한 (10MB)
  - GPX → 경로 후보 추출 (Service 위임)

---

### 경로 피드백 수집
- `SubmitFeedback(c *gin.Context)`
  - `route_id` + JSON body 입력
  - 사용자 만족도 기반 데이터 수집
  - 향후 가중치 보정/학습 트리거 역할

---

### ETL 수동 실행 (Admin)
- `TriggerETL(c *gin.Context)`
  - MockCollector 기반 ETL 즉시 실행
  - 테스트 및 운영 긴급 실행 용도

---

## 입력 검증 및 처리 패턴
- Path Param 검증 (`route_id`, `region_code`)
- Query Param 파싱 (`days`, 파일 경로 등)
- JSON 바인딩 (`ShouldBindJSON`)
- 파일 업로드 처리 (`FormFile`)
- 확장자 및 크기 제한 검증

---

## 에러 처리
- 400 Bad Request:
  - 잘못된 입력 (파일, JSON, 파라미터)
- 500 Internal Server Error:
  - Service 레이어 실패

- 일관된 응답:
```json
{ "error": "에러 메시지" }
```

---
# etl/service.go

## Role
- ETL 도메인의 **핵심 비즈니스 로직 레이어**
- 데이터 수집 → 정제 → DB 반영(Upsert)까지 전체 파이프라인 오케스트레이션
- GPX 분석을 통한 **신규 경로 후보 생성**
- 사용자 피드백을 기반으로 **가중치 보정 로직 수행**
- ETL 작업 로그 관리 및 데이터 라이프사이클 처리

---

## Architecture
- `ETLService` 구조체:
  - `Collector` 인터페이스 (데이터 수집 추상화)
  - `*sqlx.DB` (DB 접근)

- 처리 흐름:
```
Collector → ETLService → DB (Upsert / Logs / Candidates)
```

- 주요 책임 분리:
  - **Collector**: 외부 데이터 수집
  - **Service**: 비즈니스 로직 (정제, 계산, 흐름 제어)
  - **DB**: 영속성 처리

- 핵심 설계 특징:
  - **Orchestration Layer**: 여러 컴포넌트를 조합
  - **Fault Tolerance**: 개별 실패 허용 (부분 성공)
  - **확장성**: 새로운 데이터 소스 및 피드백 로직 추가 용이
  - **TODO 기반 확장 포인트**: DB 스키마 확정 후 실제 쿼리 연결

---

## Key Functions

### 안전 데이터 동기화
- `RunSafetyUpdate(ctx)`
  - 전체 지역 대상 ETL 실행 (wrapper)

- `SyncSafetyData(ctx, cfg)`
  - Collector 또는 Manual 데이터 수집
  - 각 RawData → DB Upsert 수행
  - 성공/실패 카운팅 및 ETL 로그 기록
  - 결과 요약 반환

- `upsertSafetyPoint(ctx, regionCode, item)`
  - 단일 안전 데이터 Upsert
  - 현재는 Mock(Log) 처리
  - 향후 `ON CONFLICT` 기반 UPSERT 예정

---

### GPX 분석 → 경로 후보 생성
- `AnalyzeGPX(ctx, fileBytes)`
  - GPX → `[]GPXPoint` 파싱
  - 거리 계산 + 신규 경로 후보 추출
  - 100m 이상 이격 구간 → Edge 후보 생성
  - 결과 요약 반환 (거리, 후보 개수)

---

### 경로 피드백 → 가중치 반영
- `ApplyRouteFeedback(ctx, routeID, req)`
  - 사용자 별점 → weight delta 변환
    - 1: -0.15 / 5: +0.10
  - 경로 Edge 가중치 조정 (TODO: DB 반영)
  - IssueTag 기반 추가 처리:
    - 계단 미매핑
    - 어두운 길
    - 공사 구간
    - 위험 구간
  - 학습/보정 루프의 핵심 진입점

---

### ETL 로그 조회
- `GetEtlLogs(ctx)`
  - 최근 50개 ETL 로그 조회
  - 최신 실행 시간 및 상태 반환
  - 테이블 미존재 시 fallback (빈 응답)

---

### 만료 데이터 삭제
- `DeleteOutdatedSafetyData(ctx, days)`
  - N일 이전 데이터 삭제 (최소 30일)
  - cutoff 기준 계산
  - 삭제 결과 로그 기록
  - 현재는 Mock (DB 쿼리 TODO)

---

### 내부 유틸리티
- `writeLog(ctx, jobName, status, message)`
  - ETL 작업 로그 DB 저장
  - 실패 시 로그 fallback 출력

---

## 핵심 비즈니스 로직

### 1. Weight 계산 및 반영
- 안전 데이터:
  - Collector 단계에서 weight 계산 완료
- 피드백:
  - 별점 기반 delta 적용
- 최종 목표:
  - **Graph Edge Cost에 반영되는 안전 점수 학습**

---

### 2. ETL 파이프라인
```
Raw Data → Normalize → Upsert → Log
```

- Partial Failure 허용
- 결과는 통계 기반 응답 (updated / failed)

---

### 3. GPX 기반 Graph 확장
```
User GPX → Distance Analysis → Edge Candidate
```

- 지도에 없는 길 자동 발견
- 향후 Graph DB 확장에 사용

---

### 4. Feedback → Learning Loop
```
User Feedback → Weight Adjustment → Route Quality Improvement
```

- 단순 CRUD가 아닌 **적응형 시스템**
- 추천 품질 지속 개선 구조

---

## 특징 요약
- ETL + 추천 시스템을 연결하는 **핵심 도메인 서비스**
- 데이터 수집 → 경로 생성 → 사용자 피드백까지 **폐쇄 루프(Closed Loop)** 형성
- 현재는 일부 Mock/TODO 존재 → 스키마 확정 후 완전한 데이터 파이프라인으로 확장 가능
- 향후:
  - Candidate Edge 저장
  - Safety Points 테이블 구축
  - Feedback 기반 ML/Heuristic 고도화 가능