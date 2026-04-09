#!/usr/bin/env python3
"""
국토부식 GeoJSON 경사 레이어(raw/slope/slope.json, EPSG:5179) → import_slope_json용 WGS84 배열 JSON.

출력: [ {"lat":..,"lng":..,"slope_deg":..}, ... ]

CONT: 0~100 구간은 '백분율 경사(rise/run*100)'로 보고 각도(도)로 환산,
      그보다 큰 값은 100% 경사(45°)로 상한 처리.

실행 (last-mile-backend):

  python3 -m venv scripts/.venv_slope && scripts/.venv_slope/bin/pip install pyproj
  scripts/.venv_slope/bin/python scripts/convert_slope_geojson_to_samples.py -i raw/slope/slope.json -o scripts/slope_latlng_samples.json
"""

from __future__ import annotations

import argparse
import json
import math
import sys


def cont_to_slope_deg(cont: float | None) -> float:
    if cont is None or cont <= 0:
        return 0.0
    c = min(float(cont), 100.0)
    return math.degrees(math.atan(c / 100.0))


def centroid_projected(geom: dict) -> tuple[float, float] | None:
    t = geom.get("type")
    coords = geom.get("coordinates")
    if not t or coords is None:
        return None
    xs: list[float] = []
    ys: list[float] = []
    if t == "Point":
        return float(coords[0]), float(coords[1])
    if t == "LineString":
        for p in coords:
            xs.append(float(p[0]))
            ys.append(float(p[1]))
    elif t == "MultiLineString":
        for line in coords:
            for p in line:
                xs.append(float(p[0]))
                ys.append(float(p[1]))
    else:
        return None
    if not xs:
        return None
    return sum(xs) / len(xs), sum(ys) / len(ys)


def main() -> None:
    try:
        from pyproj import Transformer
    except ImportError:
        print(
            "pyproj가 필요합니다: python3 -m venv .venv_slope && .venv_slope/bin/pip install pyproj",
            file=sys.stderr,
        )
        sys.exit(1)

    ap = argparse.ArgumentParser()
    ap.add_argument("-i", "--input", required=True, help="GeoJSON FeatureCollection (EPSG:5179)")
    ap.add_argument("-o", "--output", required=True, help="출력 JSON 배열 경로")
    args = ap.parse_args()

    with open(args.input, "r", encoding="utf-8") as f:
        data = json.load(f)

    if data.get("type") != "FeatureCollection":
        sys.exit("입력은 FeatureCollection 이어야 합니다.")

    tr = Transformer.from_crs("EPSG:5179", "EPSG:4326", always_xy=True)
    out: list[dict[str, float]] = []
    skipped = 0

    for feat in data.get("features", []):
        geom = feat.get("geometry") or {}
        xy = centroid_projected(geom)
        if xy is None:
            skipped += 1
            continue
        x, y = xy
        lng, lat = tr.transform(x, y)
        props = feat.get("properties") or {}
        cont = props.get("CONT")
        try:
            c = float(cont) if cont is not None else 0.0
        except (TypeError, ValueError):
            c = 0.0
        deg = cont_to_slope_deg(c)
        out.append({"lat": lat, "lng": lng, "slope_deg": round(deg, 4)})

    with open(args.output, "w", encoding="utf-8") as f:
        json.dump(out, f, ensure_ascii=False, separators=(",", ":"))

    print(f"[ok] {len(out)}건 → {args.output} (geometry 스킵 {skipped})")


if __name__ == "__main__":
    main()
