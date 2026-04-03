## Docker Compose (DB + Backend + Frontend)

### 준비물
- Docker + Docker Compose v2
- 리포 루트에 `.env` (없으면 `cp .env.example .env` 후 수정)

### 실행

```bash
docker compose up --build
```

- 프론트: `http://localhost:5173`
- 백엔드: `http://localhost:8081` (Swagger: `/swagger/index.html`) — `BACKEND_PORT`로 변경
- DB: `localhost:5433` (`postgres` / `POSTGRES_PASSWORD`, db: `lastmile`)

### 환경 변수

- **목록·설명·플레이스홀더**는 리포 루트 **`.env.example`** 한 파일에 모아 두었습니다.
- Compose는 **같은 디렉터리의 `.env`**를 읽어 `docker-compose.yml` 안의 `${VAR}` 치환과 서비스 `environment`에 넘깁니다.
- 백엔드 컨테이너의 `DATABASE_URL`은 compose 파일에서 `db` 호스트로 고정되어 있으며, 루트 `.env`의 `DATABASE_URL`은 **호스트에서 `go run` 할 때** 주로 씁니다.

자주 바꾸는 값 예시는 `.env.example`을 참고하면 됩니다. (아래는 요약)

```bash
POSTGRES_PASSWORD=postgres
DB_PORT=5433
BACKEND_PORT=8081
FRONTEND_PORT=5173
JWT_REFRESH_SECRET=change-me-to-a-secret-at-least-32-chars-long-please
NAVER_CLIENT_ID=
NAVER_CLIENT_SECRET=
ADMIN_SIGNUP_CODE=
VITE_API_URL=http://localhost:8081
VITE_NAVER_MAP_CLIENT_ID=
```

#### 중요: `.env`의 `$` 문자

Docker Compose는 `.env` 값 안의 `$FOO`를 변수 치환으로 해석합니다.
그래서 `JWT_REFRESH_SECRET`에 `$`가 들어있으면 값이 잘려서 백엔드가 종료될 수 있어요.

- 해결 A: `$`를 `$$`로 이스케이프
- 해결 B: `$`가 없는 시크릿 사용

예시:

```bash
JWT_REFRESH_SECRET=AFk4Ps39@Sxh768unUJCIvaZfenE$$uzT
```

### DB 초기화(볼륨 삭제)

```bash
docker compose down -v
```

### 그래프 데이터 시딩 (nodes/edges + 경로 속성)

길찾기(navigation) API는 `nodes` / `edges`가 DB에 있어야 하며, **안심 경로·경사 회피**를 쓰려면 간선에 `light_density`, `cctv_density`, `slope_grade`가 채워져 있어야 합니다.

`docker compose --profile manual run --rm seed` 는 **`Dockerfile.seed`** 이미지로 아래를 **한 번에** 실행합니다.

1. **OSM → `nodes`, `edges`** (`cmd/seed`) — 계단(`has_stair`)은 여기서 반영  
2. **`raw/songpa/songpa_cctv*.csv` + `raw/songpa/songpa_lights_20211122.csv`(또는 동일 형식 파일명)가 있으면** → `import_songpa_safety.sh` → POI 적재 + `10_update_edge_safety_density.sql` 로 **간선 밀도** 갱신  
3. **`scripts/slope_latlng_samples.json`이 있으면** → `import_slope_json` → **경사 샘플 → `edges.slope_grade`**

CSV나 경사 JSON이 없으면 해당 단계는 **자동 SKIP** 되고, 나머지는 그대로 진행됩니다.

```bash
docker compose --profile manual run --rm seed
```

환경 변수(선택): `SKIP_SONGPA=1`, `SKIP_SLOPE=1`, `OSM_FILE`, `SLOPE_JSON`(호스트 파일은 `./last_mile_backend` 볼륨 기준 경로).

### 한 번에: 시드 + scripts 보강 (호스트에 Go·psql·python 직접 설치 시)

**순서:** (1) OSM → `nodes` 먼저, `edges` 다음 (`cmd/seed`) → (2) `raw/songpa/` CCTV·조명 CSV, `scripts/slope_latlng_samples.json`(또는 `raw/slope/slope.json` 변환 후)로 **기존 간선 속성만** 갱신 (새 노드/엣지 생성 없음).

- **계단(`has_stair`)**: 별도 CSV 없음. OSM `highway=steps`는 (1) 시드에서 반영됩니다.

DB가 `localhost` 등으로 열려 있고, `last_mile_backend`에서 Go·psql·python3를 쓸 수 있을 때:

```bash
cd last_mile_backend
export DATABASE_URL='postgres://postgres:postgres@localhost:5433/lastmile?sslmode=disable'
./scripts/run_seed_and_enrich.sh
```

- `SKIP_SONGPA=1` 또는 `SKIP_SLOPE=1` 로 단계 생략 가능.
- `OSM_FILE`, `SLOPE_JSON` 으로 파일 경로 지정 가능.

그래프는 이미 있고 **CCTV·보안등·경사만 다시** 넣을 때:

```bash
cd last_mile_backend
export DATABASE_URL='postgres://postgres:postgres@localhost:5433/lastmile?sslmode=disable'
./scripts/enrich_edges_from_scripts.sh
```

(활성 `nodes`/`edges`가 없으면 스크립트가 종료합니다.)

### 송파구 CCTV·가로등만 (선택)

`last_mile_backend/raw/songpa/`의 `songpa_cctv*.csv`, `songpa_lights_*.csv` → `edges.light_density` / `cctv_density`. **호스트에 `psql`, `python3` 필요.**

```bash
cd last_mile_backend
DATABASE_URL='postgres://postgres:postgres@localhost:5433/lastmile?sslmode=disable' ./scripts/import_songpa_safety.sh
```

이후 UI의 **안심 경로(safety_priority)** 슬라이더와 **균형 경로**에서 POI 기반 밀도가 반영됩니다.

### 간선 속성만 다시 계산 (psql 없이)

`cctv_points` / `security_lights` / `slope_samples`는 그대로 두고 **간선 밀도·경사만** 다시 돌리려면 (`last_mile_backend`에서):

```bash
export DATABASE_URL='postgres://postgres:postgres@localhost:5433/lastmile?sslmode=disable'
go run ./cmd/enrich_edges
```

- `-skip-density` / `-skip-slope` 로 단계 생략 가능.

### 참고
- 코드 수정이 컨테이너에 반영되지 않으면 `docker compose up --build`를 다시 실행하세요.

