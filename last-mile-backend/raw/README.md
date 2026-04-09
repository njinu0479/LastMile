# 원시(raw) 데이터 디렉터리

ETL·시드에 **넣기 전** 공공 포털/OSM 등에서 받은 파일을 두는 곳입니다.  
(파이프라인·도구 코드는 `scripts/` 에 둡니다.)

| 경로 | 용도 |
|------|------|
| `songpa/` | 송파구 CCTV·가로등 CSV — 권장 파일명: `songpa_cctv.csv` / `songpa_cctv_combine_v2.csv` / `songpa_lights_YYYYMMDD.csv` |
| `osm/` | 서울 구역 OSM JSON (`seoul_nw.json`, `seoul_all.json` …) — 용량 큰 파일은 Git에 포함하지 않음 |
| `slope/` | 국토부식 경사 GeoJSON 원본(`slope.json`) 등 — 변환 산출물은 보통 `scripts/slope_latlng_samples.json` |
| `seoul_national/` | `import_seoul_safety_data.sh` 입력: 전국 CCTV·보안등 표준데이터 CSV (`national_cctv.csv`, `security_lights.csv`) |
| `derived/` | 같은 스크립트의 서울 필터 결과(`seoul_cctv_crime.csv` 등) — 재생성 가능 |

환경 변수로 경로를 바꿀 수 있습니다.

- `LIGHTS_CSV`, `CCTV_CSV` — 송파용 (기본: `songpa_lights_20211122.csv`, CCTV는 `songpa_cctv*.csv` 탐색)
- `OSM_FILE` — `cmd/seed` 입력 (기본값 `raw/osm/seoul_all.json`)
- `RAW_DIR`, `DERIVED_DIR` — 서울 광역 안전 임포트 (`import_seoul_safety_data.sh`, 기본 `raw/seoul_national`, `raw/derived`)

이전에 쓰던 `data/raw`·`data/derived` 대신 위 경로를 씁니다. 호환을 위해 `RAW_DIR`로 예전 디렉터리를 지정할 수 있습니다.
