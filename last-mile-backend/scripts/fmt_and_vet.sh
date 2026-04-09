#!/usr/bin/env bash
# Go 포맷 + go vet (+ 선택: golangci-lint)
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
command -v go >/dev/null 2>&1 || { echo "go 가 PATH에 없습니다." >&2; exit 1; }
gofmt -w .
go vet ./...
echo "[ok] gofmt + go vet"
if command -v golangci-lint >/dev/null 2>&1; then
  golangci-lint run ./...
  echo "[ok] golangci-lint"
else
  echo "[skip] golangci-lint 없음 — 설치: https://golangci-lint.run/welcome/install/"
fi
