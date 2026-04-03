# Last Mile — 백엔드

Go + Gin + PostgreSQL/PostGIS. API·도메인 설명은 **`README_BE.md`** (리포 루트), 실행·DB는 루트 **`README.md`** / **`README.docker.md`** 를 참고합니다.

## 환경 변수

권장: 리포지토리 **루트** `.env` 한 곳에 정의. `go run` 시 `last_mile_backend` 디렉터리에서 실행하면 `main.go` 가 루트 `.env` 를 자동으로 읽은 뒤, 필요 시 이 디렉터리의 `.env` 로 덮어씁니다.

## 스크립트

- `scripts/fmt_and_vet.sh` — `gofmt`, `go vet`, (선택) `golangci-lint`
- 시드·데이터: `scripts/` 및 `raw/README.md`
