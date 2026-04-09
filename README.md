## Last Mile

단순한 최단 거리가 아닌, **사용자의 성향/상황을 반영한 보행 경로**를 제공하는 프로젝트입니다.

### 한눈에 보기

| 무엇 | 어디 |
|------|------|
| 도커로 전체 띄우기 | 아래 **빠른 시작** |
| 환경 변수 목록(샘플) | 리포 루트 **`.env.example`** → 복사해 **`.env`** 생성 |
| Compose 포트·시크릿·`$` 이스케이프 | **`README.docker.md`** |
| 백엔드 구조·API 심화 | **`last-mile-backend/README.md`** |
| 프론트 파일별 설명 | **`last-mile-frontend/README.md`** |

### 빠른 시작 (Docker Compose)

1. 리포 루트에 `.env`가 없다면: `cp .env.example .env` 후 값 수정 (시크릿은 커밋하지 않음).
2. `docker compose up --build`
3. (최초 1회) 그래프 시딩: `docker compose --profile manual run --rm seed`

기본 URL·포트:

- 프론트: `http://localhost:5173`
- 백엔드: `http://localhost:8081` (Swagger: `/swagger/index.html`) — `BACKEND_PORT`로 조정
- DB: `localhost:5433`, DB 이름 `lastmile`

### 환경 변수 (통합)

- **단일 소스**: 리포지토리 **루트**의 `.env` (Compose 치환 + 로컬 개발).
- **Vite**: `last-mile-frontend/vite.config.ts`의 `envDir`이 루트를 가리키므로 `VITE_*`는 루트 `.env`에만 두면 됩니다.
- **Go**: `last-mile-backend`에서 실행 시 루트 `.env`를 먼저 읽고, 같은 디렉터리의 `.env`로 덮어씁니다.
- 백엔드/프론트 하위의 `.env.example`은 루트 템플릿을 가리키는 안내용입니다.

### 로컬 개발 (Compose 없이)

- 백엔드: `cd last-mile-backend` 후 `go run .` — DB는 `.env`의 `DATABASE_URL`(보통 `localhost:5433`)에 맞출 것.
- 프론트: `cd last-mile-frontend` 후 `npm run dev` — `VITE_API_URL`을 백엔드 주소에 맞출 것.

### 개발·코드 스타일

- 프론트: `cd last-mile-frontend` → `npm run lint` / `npm run format` (`format:check`는 CI용).
- 백엔드: `last-mile-backend/scripts/fmt_and_vet.sh` — `golangci-lint`는 선택 설치 (`.golangci.yml`).

---

## 프로젝트 개요

### Project name : Last Mile
### Core Objective : 단순한 최단 거리가 아닌, 사용자의 성향 및 상황을 반영한 최적의 '보행 경로' 제공

## 문제 정의

## 기존 방식의 한계

### 1. 고정된 프리셋의 한계
- 기존 서비스 (네이버, 카카오 맵)은 '계단 회피','큰 길' 등 몇 가지 고정된 옵션만을 제공함. 사용자가 '조금 돌아가더라도 가로등이 많은 길' 이나, '공사 구간을 피하고 싶은 상황' 등 세밀한 요구 사항을 조합하기 어려움.

### 2. 이진법적 로직의 한계
- 계단이 있으면 아예 배제하거나, 큰 길만 고집하는 방식으로 유연함이 떨어짐. 특정 사용자에게는 "약간의 계단"은 괜찮으나 "경사가 급한 길"은 절대 안 될 수 있음. 즉, 사용자의 복합적인 요구사항을 수용하지 못함
- 내부 가중치가 고정되어 있어, 사용자마다 다른 '불편함의 정도'를 수치화하여 반영하지 못함. 

### 3. 데이터 통합의 부재
- 공공데이터(CCTV, 보안등 및 가로등, 사고 다발 지역)와 실시간 변수 (현재 시간대, 날씨)가 경로 가중치에 유기적으로 결합되어 있지 않음

### 4. 공원이나 광장을 line 데이터로 취급
- 우리 프로젝트에서는 공원이나 광장을 면(polygon) 데이터로 취급할 것임.
- Spatial 도메인은 공원의 경계와 장애물 정보를 제공하고, Navigation 엔진은 공원 진입점(Entry)과 진출점(Exit) 사이를 가로막는 장애물이 없다면, 직선 거리(Euclidean Distance)로 가중치를 계산해서 경로에 병합. 이 과정에서 Go의 math 패키지를 활용한 기하 연산 성능을 최대로 끌어올려줘.

---
# Proposed Solution

## 개선 방향

### 1. CustomPath
- multi-select & multi-level UI.
- 계단 회피 (상/중/하/off)
- 오르막 회피 (상/중/하/off)
- 안심 경로 (가로등/CCTV 기반 가중치 부여)
- 대로 우선 등

### 2. Dynamic Cost Function
- 사용자가 선택한 레벨에 따라, 각 요소의 penalty Coefficient 를 할당
- Total_Cost = Distance * (1+Σ(Feature_Penalty * User_Intensity))
- Ex) '계단 회피(상)' 선택 시 계단이 포함된 간선의 가중치를 5배로 높여 계산

---
# Logic & Tech Stack

## 사용 기술 스택

### 1. Language : go
	- 빠른 연산, python 대비 압도적 성능 우위. goroutine을 활용하여 가중치를 병렬로 계산하는 로직을 `navigation/engine.go`에 구현.

### 2. Architecture
```
last-mile-backend/
├── main.go                 # [공통] 앱 실행 (Python의 main.py)
├── go.mod                  # 의존성 관리 (Python의 requirements.txt)
│
├── core/                   # 🛠️ [공통] 설정(Env), 보안, 에러 처리
├── db/                     # 🛠️ [공통] DB 연결 (PostgreSQL/PostGIS)
│
├── users/                  # 👤 사용자 및 권한
│   ├── handler.go          # API 엔드포인트 (Router 역할)
│   ├── service.go          # 로그인/회원가입 로직
│   └── repository.go       # DB 쿼리 (Model 역할)
│
├── spatial/                # 🗺️ 지도 데이터 & 제보
│   ├── handler.go          # API 엔드포인트
│   ├── service.go          # 쪽문 추가, 제보 처리 로직
│   └── repository.go       # PostGIS 공간 쿼리 실행
│
├── navigation/             # 🧭 맞춤 경로 생성
│   ├── handler.go          # API 엔드포인트
│   ├── service.go          # 경로 요청 처리 및 포맷팅
│   └── engine.go           # 🧠 가중치 기반 다익스트라 알고리즘 (핵심)
│
└── etl/                    # 🔄 데이터 파이프라인
    ├── handler.go          # API 엔드포인트 (내부용)
    ├── service.go          # 가중치 업데이트 스케줄링
    └── collector.go        # 외부 API(네이버, 공공데이터) 수집
```
### 3. API Specification & Domain Roadmap

1) Users Domain (Focus: Auth, User Preferences, Data Privacy)
- [POST] /api/v1/users/signup
	: Description: 계정 생성 및 보행 환경(기본값) 설정. (회원가입 시 가중치는 모두 0으로 초기화)
	: Body: {"email": "...", "password": "...", "user_type": "standard|wheelchair|stroller"}
	: Security: 비밀번호 복잡성 검증 및 중복 가입 방지.
- [POST] /api/v1/users/login
	: Description: 이메일/비밀번호 인증 후 토큰 발급.
	: Response: {"access_token": "...", "refresh_token": "...", "expires_at": "..."}
	: Security: 타이밍 어택(Timing Attack) 방어 로직 적용.
- [POST] /api/v1/users/refresh
	: Description: 유효한 Refresh Token을 사용하여 새로운 Access Token 쌍 발급.
	: Security: Token Rotation 적용 (기존 Refresh Token 즉시 무효화).
- [GET] /api/v1/users/me
	: Description: 현재 로그인한 사용자의 프로필 및 가중치 설정 조회.
	: Auth: Authorization: Bearer {access_token}
- [PATCH] /api/v1/users/me/preferences
	: Description: (핵심 엔진 연동) 사용자의 상세 회피/선호 강도(0~3) 수정.
	: Body: {"stair_avoidance": 2, "slope_avoidance": 1, ...} (부분 업데이트 지원)
- [DELETE] /api/v1/users/me
	: Description: 회원 탈퇴 및 PII(개인식별정보) 즉시 익명화 처리.
	: Security: Soft Delete 적용 및 모든 리프레시 토큰 즉시 파기.
- [관리자 전용] /api/v1/spatial/gateways/pending
	: Description: 검토 대기 중인 지름길 제보 목록 조회.
	: Auth: Role: admin 권한 필요.

2) Spatial Domain (Focus: Micro-mapping, PostGIS Geometry, User Reports)
- [POST] /api/v1/spatial/gateways
	: Description: 기존 지도에 없는 건물 쪽문, 지하도 출입구 등 점유 데이터 등록. 그리고 공원 진입이 가능한 실제 통로 위치 등록.
	: Body: {"lat": float, "lng": float, "type": "string", "properties": {}}
- [POST] /api/v1/spatial/reports
	: Description: 공사, 사고, 가로등 고장 등 실시간 위험 요소 제보.
- [GET] /api/v1/spatial/areas/{area_id}/visibility-graph
	: Description: 광장이나 공원 내부를 가로지르는 최적 가시 그래프 경로 계산. 
- [GET] /api/v1/spatial/areas/{area_id}/geometry
	: Description: 공원의 외곽 경계, 장애물(Holes), 그리고 출입구(Gateways) 좌표 데이터를 제공
- [GET] /api/v1/spatial/search
	: Description: 네이버 API를 활용한 장소 검색 및 좌표 반환.
- [GET] /api/v1/spatial/graph-context
	: Description: 특정 영역(BBox) 내의 모든 노드와 엣지 데이터를 해시 테이블 구성용 JSON으로 반환.
	: Query Params: min_lat, min_lng, max_lat, max_lng
* [POST] /api/v1/spatial/gateways: 유저가 등록한 지름길은 초기 상태 pending으로 저장. 이후 관리자 권한을 가진 유저가 이를 approved로 변경해야만 navigation 엔진의 그래프에 합류됨.

3) Navigation Domain (Focus: Core Routing Engine, Multi-weight Algorithm (Go's Performance))
- [POST] /api/v1/navigation/route
	: Description: (프로젝트 엔진) 출발/도착지와 사용자 강도 설정을 조합하여 3종 경로(최단, 균형, 안심) 산출. 또한, 일반 도로 네트워크와 공원 프리-워킹 메쉬를 통합하여 경로 산출. 공원 내부 진입 시, 선형 경로가 아닌 출입구 간 '최단 가시 거리'를 계산하여 반영.
	: Logic : 출발/도착지 기반 BBox 설정. Spatial 도메인으로부터 해당 영역의 그래프 데이터를 메모리 해시 테이블로 로드. 사용자의 상/중/하 가중치를 해시 테이블의 각 Edge에 즉시 적용. 길찾기 엔진 가동 (다익스트라, A* 알고리즘 등)
	: Body: {"origin": {}, "destination": {}, "custom_weights": {"stair": 2, "slope": 1}}
- [GET] /api/v1/spatial/amenities
	: Description: 현재 지도 뷰포트 내의 CCTV, 가로등, 안전벨 등 POI 데이터 조회.
- [GET] /api/v1/navigation/edges/{edge_id}/safety-score
	: Description: 특정 길(Edge)의 조명 밀도, 사고 이력 기반 통합 안전 점수 반환. 가능하다면 공원 내부 횡단 시의 안전 점수(가로등 밀도 등) 제공.
- [GET] /api/v1/navigation/detour-index
	: Description: 추천 경로가 직선 거리 대비 얼마나 우회하는지 분석(성능 지표).

4) ETL Domain (Focus: Data Pipeline, Batch Processing, Weight Feedback Loop)
- [PUT] /api/v1/internal/etl/safety-data/{region_code}
	: Description: 공공데이터 포털의 안전 시설물 데이터를 Upsert 방식으로 DB 동기화.
- [POST] /api/v1/spatial/gpx/upload
	: Description: 실제 보행 GPX 데이터를 분석하여 지도에 없는 '새로운 길' 후보지 추출.
- [POST] /api/v1/navigation/routes/{route_id}/feedback
	: Description: (중요) 사용자의 경로 만족도 피드백을 수집하여 해당 구역 가중치 보정 로직 트리거.
- [GET] /api/v1/internal/etl/logs
	: Description: 배치 작업의 성공/실패 여부 및 데이터 업데이트 로그 확인.
* [Logic] Data Validation: OSM 데이터 수집 시, 보행 가능 도로(highway) 태그가 명확한 데이터만 필터링하고, 공공데이터(CCTV 등)와 위치가 중복되는 경우 교차 검증하여 신뢰도 점수 부여.

---
# Project Workflow (Data & Rendering Flow)

## 이해를 돕기 위한 프론트엔드부터 백엔드까지의 데이터 흐름 정리

### 1. 프론트엔드
- 기술스택 : React. 지도 라이브러리는 react-naver-maps
- 시나리오 : 사용자로부터 목적지 텍스트 입력 받음 → spatial/search 호출하여 좌표 획득 -> navigation/route 호출하여 경로(GeoJSON) 수신. -> 수신된 좌표 배열을 지도 위에 Polyline으로 렌더링. -> 사용자가 지도 위를 롱탭하면 spatial/gateways로 지름길 제보.

### 2. 백엔드 (데이터 확인 및 경로 계산)
- 데이터 소스 : POSTGIS(우리 DB), 네이버 (지명 검색), OSM & 공공데이터 (ETL을 통해 우리 DB에 적재된 상태)
- 계산 시점 : 사용자가 '경로 찾기' 버튼을 누르는 순간!
- 계산 장소 : navigation/engine.go (메모리에 해시 테이블로 올린 구역 데이터 위에서 고루틴 가동)

---
# 권장하는 구현 순서 (로드맵)
- 현재 파일 디렉토리는 모두 로컬에 구현해놓은 상태! 그러므로 소스파일별로 코드를 작성해주길 바람. 
- Step 1: Navigation (engine.go)
- Step 2: Spatial (repository.go)
- Step 3: Users (service.go & handler.go)
- Step 4: ETL (collector.go)
- Step 5: Frontend (React)