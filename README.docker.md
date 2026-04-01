## Docker Compose (DB + Backend + Frontend)

### 준비물
- Docker + Docker Compose v2

### 실행

```bash
cd .
docker compose up --build
```

- 프론트엔드: `http://localhost:5173`
- 백엔드: `http://localhost:8080` (Swagger: `http://localhost:8080/swagger/index.html`)
- DB: `localhost:5433` (user/pass: `postgres/postgres`, db: `lastmile`)

### 환경 변수 오버라이드 (선택)

`docker-compose.yml` 옆(리포지토리 루트)에 `.env`를 만들어 아래 값을 오버라이드할 수 있어요:

```bash
JWT_REFRESH_SECRET=change-me-to-a-secret-at-least-32-chars-long-please
ADMIN_SIGNUP_CODE=your-admin-invite-code
NAVER_CLIENT_ID=...
NAVER_CLIENT_SECRET=...
VITE_NAVER_MAP_CLIENT_ID=...
DB_PORT=5433
BACKEND_PORT=8080
FRONTEND_PORT=5173
POSTGRES_PASSWORD=postgres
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

### 그래프 데이터 시딩 (nodes/edges)

길찾기(navigation) API는 `nodes` / `edges`가 DB에 있어야 동작합니다.

```bash
docker compose --profile manual run --rm seed
```

### 참고
- 코드 수정이 컨테이너에 반영되지 않으면 `docker compose up --build`를 다시 실행하세요.

