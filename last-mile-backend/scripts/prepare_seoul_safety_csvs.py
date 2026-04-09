import argparse
import csv
import pathlib
import re
from typing import Iterable


def _lower(s: str | None) -> str:
    return (s or "").strip().lower()


def _find_col(cols: list[str], candidates: Iterable[str]) -> str | None:
    lc = {c.strip().lower(): c for c in cols}
    for cand in candidates:
        if cand.lower() in lc:
            return lc[cand.lower()]
    return None


def _to_float(s: str) -> float | None:
    try:
        return float(str(s).strip())
    except Exception:
        return None


def filter_cctv(input_csv: pathlib.Path, output_csv: pathlib.Path) -> None:
    with input_csv.open("r", encoding="utf-8-sig", newline="") as f:
        r = csv.DictReader(f)
        if not r.fieldnames:
            raise SystemExit("CCTV CSV has no header.")

        sido_col = _find_col(r.fieldnames, ["시도명", "시도", "시도명칭"])
        purpose_col = _find_col(r.fieldnames, ["설치목적구분", "설치목적", "설치목적구분명"])
        lat_col = _find_col(r.fieldnames, ["위도", "위도값", "latitude"])
        lng_col = _find_col(r.fieldnames, ["경도", "경도값", "longitude"])
        addr_col = _find_col(r.fieldnames, ["주소", "소재지지번주소", "소재지도로명주소", "설치위치"])
        ym_col = _find_col(r.fieldnames, ["설치연월", "설치연도", "설치년월"])
        org_col = _find_col(r.fieldnames, ["관리기관명", "관리기관", "관리기관명칭"])

        missing = [k for k, v in {
            "시도명": sido_col,
            "설치목적": purpose_col,
            "위도": lat_col,
            "경도": lng_col,
        }.items() if v is None]
        if missing:
            raise SystemExit(f"CCTV CSV is missing required columns: {', '.join(missing)}")

        crime_re = re.compile(r"(방범|생활방범|범죄예방)", re.IGNORECASE)

        output_csv.parent.mkdir(parents=True, exist_ok=True)
        with output_csv.open("w", encoding="utf-8", newline="") as out:
            w = csv.DictWriter(out, fieldnames=[
                "purpose", "address", "installed_ym", "mgmt_org", "lat", "lng"
            ])
            w.writeheader()

            kept = 0
            for row in r:
                if (row.get(sido_col) or "").strip() != "서울특별시":
                    continue
                purpose = (row.get(purpose_col) or "").strip()
                if not crime_re.search(purpose):
                    continue
                lat = _to_float(row.get(lat_col, ""))
                lng = _to_float(row.get(lng_col, ""))
                if lat is None or lng is None:
                    continue
                w.writerow({
                    "purpose": purpose,
                    "address": (row.get(addr_col) or "").strip() if addr_col else "",
                    "installed_ym": (row.get(ym_col) or "").strip() if ym_col else "",
                    "mgmt_org": (row.get(org_col) or "").strip() if org_col else "",
                    "lat": f"{lat:.7f}",
                    "lng": f"{lng:.7f}",
                })
                kept += 1

    print(f"[ok] CCTV filtered rows: {kept}")


def filter_lights(input_csv: pathlib.Path, output_csv: pathlib.Path) -> None:
    with input_csv.open("r", encoding="utf-8-sig", newline="") as f:
        r = csv.DictReader(f)
        if not r.fieldnames:
            raise SystemExit("Security lights CSV has no header.")

        sido_col = _find_col(r.fieldnames, ["시도명", "시도", "시도명칭"])
        addr_col = _find_col(r.fieldnames, ["소재지지번주소", "소재지도로명주소", "주소", "설치위치"])
        lat_col = _find_col(r.fieldnames, ["위도", "위도값", "latitude"])
        lng_col = _find_col(r.fieldnames, ["경도", "경도값", "longitude"])
        type_col = _find_col(r.fieldnames, ["설치형태", "설치유형", "등종류", "등기구형태"])
        org_col = _find_col(r.fieldnames, ["관리기관명", "관리기관", "관리기관명칭"])

        missing = [k for k, v in {
            "시도명": sido_col,
            "위도": lat_col,
            "경도": lng_col,
        }.items() if v is None]
        if missing:
            raise SystemExit(f"Security lights CSV is missing required columns: {', '.join(missing)}")

        output_csv.parent.mkdir(parents=True, exist_ok=True)
        with output_csv.open("w", encoding="utf-8", newline="") as out:
            w = csv.DictWriter(out, fieldnames=[
                "address", "install_type", "mgmt_org", "lat", "lng"
            ])
            w.writeheader()

            kept = 0
            for row in r:
                if (row.get(sido_col) or "").strip() != "서울특별시":
                    continue
                lat = _to_float(row.get(lat_col, ""))
                lng = _to_float(row.get(lng_col, ""))
                if lat is None or lng is None:
                    continue
                w.writerow({
                    "address": (row.get(addr_col) or "").strip() if addr_col else "",
                    "install_type": (row.get(type_col) or "").strip() if type_col else "",
                    "mgmt_org": (row.get(org_col) or "").strip() if org_col else "",
                    "lat": f"{lat:.7f}",
                    "lng": f"{lng:.7f}",
                })
                kept += 1

    print(f"[ok] Lights filtered rows: {kept}")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--cctv-in", type=pathlib.Path, required=True)
    ap.add_argument("--lights-in", type=pathlib.Path, required=True)
    ap.add_argument("--out-dir", type=pathlib.Path, default=pathlib.Path("data/derived"))
    args = ap.parse_args()

    filter_cctv(args.cctv_in, args.out_dir / "seoul_cctv_crime.csv")
    filter_lights(args.lights_in, args.out_dir / "seoul_security_lights.csv")


if __name__ == "__main__":
    main()

