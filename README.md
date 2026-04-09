## Last Mile

단순한 최단거리가 아니라, 상황/선호에 따라 **보행 경로를 선택**할 수 있게 만드는 프로젝트입니다.

### 빠른 링크

| 항목 | 문서 |
|---|---|
| 전체 실행 (Docker Compose) | 아래 **빠른 시작** |
| 환경 변수 템플릿 | 루트 `.env.example` |
| Compose 사용 팁 (포트/시크릿/`$`) + 시딩 | `README.docker.md` |
| 백엔드 문서 (구조·API) | `last-mile-backend/README.md` |
| 프론트 문서 (구성·화면) | `last-mile-frontend/README.md` |

### 빠른 시작 (Docker Compose)

```bash
cp .env.example .env
docker compose up --build

# 최초 1회(또는 DB 초기화 후): 그래프 시딩
docker compose --profile manual run --rm seed
```

기본 주소:

- 프론트: `http://localhost:5173`
- 백엔드: `http://localhost:8081` (Swagger: `/swagger/index.html`)
- DB: `localhost:5433` (db: `lastmile`)

### 로컬 개발 (Compose 없이)

백엔드:

```bash
cd last-mile-backend
go run .
```

프론트:

```bash
cd last-mile-frontend
npm install
npm run dev
```

### 환경 변수

- **단일 소스**: 루트 `.env`
- **프론트(Vite)**: `VITE_*`는 루트 `.env`에서 읽습니다.
- **백엔드(Go)**: 기본은 루트 `.env`를 읽고, 필요하면 `last-mile-backend/.env`로 덮어쓸 수 있습니다.

### 개발 명령어

- 프론트: `cd last-mile-frontend` → `npm run lint`, `npm run format`
- 백엔드: `last-mile-backend/scripts/fmt_and_vet.sh` (선택: `golangci-lint`)

### 시딩/데이터 메모

- 길찾기 API는 DB에 `nodes`/`edges`가 있어야 동작합니다.
- 시딩은 OSM 기반 그래프를 만들고(필수), 선택 데이터(CCTV/가로등/경사)가 있으면 간선 속성까지 채웁니다.
- 자세한 설명과 옵션은 `README.docker.md`를 참고하세요.

