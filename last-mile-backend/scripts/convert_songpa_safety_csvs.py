#!/usr/bin/env python3
"""
송파구 오픈데이터 CSV → cctv_points / security_lights용 표준 CSV로 변환.

입력(송파구 오픈데이터 형식, 파일명은 영어 권장: raw/songpa/songpa_cctv*.csv, songpa_lights_*.csv):
  - CCTV CSV: 순번,구분,위도,경도
  - 조명 CSV: 순번,구분,일련번호,위도,경도

출력:
  - cctv_normalized.csv: purpose,address,installed_ym,mgmt_org,lat,lng
  - lights_normalized.csv: address,install_type,mgmt_org,lat,lng

CCTV·조명은 원본 행 수를 유지합니다(송파구 공개 건수와 일치).
동일 좌표가 여러 건이어도 각각 한 행으로 둡니다. (--dedupe-coords 로 옛 동작 가능)
"""

from __future__ import annotations

import argparse
import csv
import pathlib
from typing import Any


def _to_float(s: str) -> float | None:
    try:
        return float(str(s).strip())
    except Exception:
        return None


def _norm_key(lat: float, lng: float) -> tuple[str, str]:
    return (f"{lat:.6f}", f"{lng:.6f}")


def _write_cctv(rows: list[dict[str, Any]], out: pathlib.Path, dedupe_coords: bool) -> int:
    out.parent.mkdir(parents=True, exist_ok=True)
    seen: set[tuple[str, str]] | None = set() if dedupe_coords else None
    kept = 0
    with out.open("w", encoding="utf-8", newline="") as f:
        w = csv.DictWriter(
            f,
            fieldnames=["purpose", "address", "installed_ym", "mgmt_org", "lat", "lng"],
        )
        w.writeheader()
        for row in rows:
            purpose = (row.get("구분") or "").strip() or "CCTV"
            lat = _to_float(row.get("위도") or "")
            lng = _to_float(row.get("경도") or "")
            if lat is None or lng is None:
                continue
            if seen is not None:
                k = _norm_key(lat, lng)
                if k in seen:
                    continue
                seen.add(k)
            w.writerow(
                {
                    "purpose": purpose,
                    "address": "",
                    "installed_ym": "",
                    "mgmt_org": "송파구",
                    "lat": f"{lat:.7f}",
                    "lng": f"{lng:.7f}",
                }
            )
            kept += 1
    return kept


def _write_lights(rows: list[dict[str, Any]], out: pathlib.Path, dedupe_coords: bool) -> int:
    out.parent.mkdir(parents=True, exist_ok=True)
    seen: set[tuple[str, str]] | None = set() if dedupe_coords else None
    kept = 0
    with out.open("w", encoding="utf-8", newline="") as f:
        w = csv.DictWriter(
            f,
            fieldnames=["address", "install_type", "mgmt_org", "lat", "lng"],
        )
        w.writeheader()
        for row in rows:
            lat = _to_float(row.get("위도") or "")
            lng = _to_float(row.get("경도") or "")
            if lat is None or lng is None:
                continue
            if seen is not None:
                k = _norm_key(lat, lng)
                if k in seen:
                    continue
                seen.add(k)
            install_type = (row.get("구분") or "").strip() or "조명"
            serial = (row.get("일련번호") or "").strip()
            w.writerow(
                {
                    "address": serial,
                    "install_type": install_type,
                    "mgmt_org": "송파구",
                    "lat": f"{lat:.7f}",
                    "lng": f"{lng:.7f}",
                }
            )
            kept += 1
    return kept


def _read_csv(path: pathlib.Path) -> list[dict[str, Any]]:
    for enc in ("utf-8-sig", "utf-8", "cp949", "euc-kr"):
        try:
            with path.open("r", encoding=enc, newline="") as f:
                r = csv.DictReader(f)
                if not r.fieldnames:
                    raise SystemExit(f"헤더 없음: {path}")
                return list(r)
        except UnicodeDecodeError:
            continue
    raise SystemExit(f"CSV 인코딩을 읽을 수 없습니다 (utf-8/cp949/euc-kr 시도): {path}")


def _default_songpa_dir() -> pathlib.Path:
    return pathlib.Path(__file__).resolve().parent.parent / "raw" / "songpa"


def main() -> None:
    songpa = _default_songpa_dir()
    p = argparse.ArgumentParser()
    p.add_argument(
        "--cctv",
        type=pathlib.Path,
        default=songpa / "songpa_cctv_combine_v2.csv",
    )
    p.add_argument(
        "--lights",
        type=pathlib.Path,
        default=songpa / "songpa_lights_20211122.csv",
    )
    p.add_argument("--out-dir", type=pathlib.Path, required=True)
    p.add_argument(
        "--dedupe-coords",
        action="store_true",
        help="위·경도(소수 6자리) 기준으로 한 좌표당 1건만 남김 (경로 밀도 과대 방지용)",
    )
    args = p.parse_args()

    if not args.cctv.is_file():
        raise SystemExit(f"CCTV CSV 없음: {args.cctv}")
    if not args.lights.is_file():
        raise SystemExit(f"조명 CSV 없음: {args.lights}")

    args.out_dir.mkdir(parents=True, exist_ok=True)
    cctv_out = args.out_dir / "cctv_normalized.csv"
    lights_out = args.out_dir / "lights_normalized.csv"

    cctv_rows = _read_csv(args.cctv)
    light_rows = _read_csv(args.lights)

    n_c = _write_cctv(cctv_rows, cctv_out, args.dedupe_coords)
    n_l = _write_lights(light_rows, lights_out, args.dedupe_coords)
    label = "고유 좌표" if args.dedupe_coords else "행"
    print(f"[ok] CCTV {label}: {n_c} → {cctv_out}")
    print(f"[ok] 조명 {label}: {n_l} → {lights_out}")


if __name__ == "__main__":
    main()
