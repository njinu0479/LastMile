#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

DB_URL="${DATABASE_URL:-}"
if [[ -z "$DB_URL" ]]; then
  echo "DATABASE_URL is not set. Run from last_mile_backend with .env present." >&2
  exit 1
fi

# 공공포털 전국 CSV 원본·필터 산출물 (용량 큼 → raw/README.md, .gitignore 참고)
RAW_DIR="${RAW_DIR:-$ROOT_DIR/raw/seoul_national}"
DERIVED_DIR="${DERIVED_DIR:-$ROOT_DIR/raw/derived}"

NATIONAL_CCTV_CSV="${NATIONAL_CCTV_CSV:-$RAW_DIR/national_cctv.csv}"
SECURITY_LIGHTS_CSV="${SECURITY_LIGHTS_CSV:-$RAW_DIR/security_lights.csv}"

if [[ ! -f "$NATIONAL_CCTV_CSV" ]]; then
  echo "Missing CCTV CSV: $NATIONAL_CCTV_CSV" >&2
  echo "Download '전국CCTV표준데이터' as CSV and place it there." >&2
  exit 1
fi

if [[ ! -f "$SECURITY_LIGHTS_CSV" ]]; then
  echo "Missing lights CSV: $SECURITY_LIGHTS_CSV" >&2
  echo "Download '전국보안등정보표준데이터' as CSV and place it there." >&2
  exit 1
fi

echo "[1/4] Create tables"
psql "$DB_URL" -f "$ROOT_DIR/scripts/sql/00_create_safety_tables.sql"

echo "[2/4] Filter to Seoul + crime-prevention CCTV"
python3 "$ROOT_DIR/scripts/prepare_seoul_safety_csvs.py" \
  --cctv-in "$NATIONAL_CCTV_CSV" \
  --lights-in "$SECURITY_LIGHTS_CSV" \
  --out-dir "$DERIVED_DIR"

echo "[3/4] Import CSVs"
psql "$DB_URL" -v ON_ERROR_STOP=1 <<SQL
\\copy cctv_points(purpose,address,installed_ym,mgmt_org,lat,lng) FROM '${DERIVED_DIR}/seoul_cctv_crime.csv' WITH (FORMAT csv, HEADER true, ENCODING 'UTF8');
\\copy security_lights(address,install_type,mgmt_org,lat,lng) FROM '${DERIVED_DIR}/seoul_security_lights.csv' WITH (FORMAT csv, HEADER true, ENCODING 'UTF8');
SQL

echo "[4/4] Update edge densities"
psql "$DB_URL" -f "$ROOT_DIR/scripts/sql/10_update_edge_safety_density.sql"

echo "[ok] Done"

