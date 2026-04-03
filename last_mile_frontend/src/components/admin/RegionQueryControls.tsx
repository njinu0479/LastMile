// 관리자 페이지 공통: 중심·반경으로 BBox 조회 + 고급 모서리 입력 + 지도 화면 범위

import { forwardRef, useImperativeHandle, useMemo, useState } from "react";
import type L from "leaflet";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Label } from "../ui/label";
import {
  bboxFromCenterRadiusKm,
  centerRadiusFromBBox,
  clampBBoxSpan,
  stringsFromBBox,
  type BBoxStrings,
} from "../../lib/adminMapRegion";

type EditSource = "center" | "corners";

const PRESETS: { label: string; km: number }[] = [
  { label: "500m", km: 0.5 },
  { label: "1km", km: 1 },
  { label: "2km", km: 2 },
  { label: "5km", km: 5 },
  { label: "10km", km: 10 },
];

function parseBBox(b: BBoxStrings): { ok: true; n: BBoxStrings } | { ok: false } {
  const minLat = parseFloat(b.minLat);
  const minLng = parseFloat(b.minLng);
  const maxLat = parseFloat(b.maxLat);
  const maxLng = parseFloat(b.maxLng);
  if (![minLat, minLng, maxLat, maxLng].every(Number.isFinite)) return { ok: false };
  if (minLat >= maxLat || minLng >= maxLng) return { ok: false };
  return { ok: true, n: b };
}

export type RegionQueryControlsHandle = {
  /** 지도 클릭 좌표를 중심 위·경도 필드에 반영 */
  applyCenterFromMap: (lat: number, lng: number) => void;
};

type Props = {
  bbox: BBoxStrings;
  setBbox: (b: BBoxStrings) => void;
  onFetch: (bbox: BBoxStrings) => void | Promise<void>;
  loading: boolean;
  mapRef?: React.RefObject<L.Map | null>;
  queryButtonLabel?: string;
  /** 지도 인스턴스가 붙은 뒤 true로 바꿔 주면(리렌더) “지도 영역” 버튼을 쓸 수 있음 */
  mapReady?: boolean;
  /** true일 때 부모가 지도 click으로 applyCenterFromMap 호출 */
  pickCenterOnMap?: boolean;
  onPickCenterOnMapChange?: (active: boolean) => void;
  /** 조회 버튼 오른쪽 (limit, cap 등) */
  trailing?: React.ReactNode;
};

function initialSimpleFields(b: BBoxStrings) {
  const minLat = parseFloat(b.minLat);
  const minLng = parseFloat(b.minLng);
  const maxLat = parseFloat(b.maxLat);
  const maxLng = parseFloat(b.maxLng);
  if (
    ![minLat, minLng, maxLat, maxLng].every(Number.isFinite) ||
    minLat >= maxLat ||
    minLng >= maxLng
  ) {
    return { centerLat: "", centerLng: "", radiusKm: "2" };
  }
  const { lat, lng, rKm } = centerRadiusFromBBox(minLat, minLng, maxLat, maxLng);
  return {
    centerLat: lat.toFixed(6),
    centerLng: lng.toFixed(6),
    radiusKm: String(Math.round(rKm * 100) / 100),
  };
}

export const RegionQueryControls = forwardRef<RegionQueryControlsHandle, Props>(
  function RegionQueryControls(
    {
      bbox,
      setBbox,
      onFetch,
      loading,
      mapRef,
      mapReady = true,
      queryButtonLabel = "이 범위로 조회",
      pickCenterOnMap = false,
      onPickCenterOnMapChange,
      trailing,
    },
    ref,
  ) {
    const [editSource, setEditSource] = useState<EditSource>("center");
    const [centerLat, setCenterLat] = useState(() => initialSimpleFields(bbox).centerLat);
    const [centerLng, setCenterLng] = useState(() => initialSimpleFields(bbox).centerLng);
    const [radiusKm, setRadiusKm] = useState(() => initialSimpleFields(bbox).radiusKm);

    const derivedSimple = useMemo(() => initialSimpleFields(bbox), [bbox]);
    const displayCenterLat = editSource === "corners" ? derivedSimple.centerLat : centerLat;
    const displayCenterLng = editSource === "corners" ? derivedSimple.centerLng : centerLng;
    const displayRadiusKm = editSource === "corners" ? derivedSimple.radiusKm : radiusKm;

    useImperativeHandle(
      ref,
      () => ({
        applyCenterFromMap(lat: number, lng: number) {
          if (!Number.isFinite(lat) || !Number.isFinite(lng)) return;
          setCenterLat(lat.toFixed(6));
          setCenterLng(lng.toFixed(6));
          setEditSource("center");
        },
      }),
      [],
    );

    const runFetch = async () => {
      let effective: BBoxStrings;
      if (editSource === "center") {
        const clat = parseFloat(centerLat);
        const clng = parseFloat(centerLng);
        const r = parseFloat(radiusKm);
        if (!Number.isFinite(clat) || !Number.isFinite(clng) || !Number.isFinite(r)) {
          return;
        }
        effective = stringsFromBBox(bboxFromCenterRadiusKm(clat, clng, r));
        setBbox(effective);
      } else {
        const p = parseBBox(bbox);
        if (!p.ok) return;
        effective = stringsFromBBox(
          clampBBoxSpan(
            parseFloat(bbox.minLat),
            parseFloat(bbox.minLng),
            parseFloat(bbox.maxLat),
            parseFloat(bbox.maxLng),
          ),
        );
        setBbox(effective);
      }
      await onFetch(effective);
    };

    const applyMapBounds = () => {
      const map = mapRef?.current;
      if (!map) return;
      const b = map.getBounds();
      const sw = b.getSouthWest();
      const ne = b.getNorthEast();
      const c = clampBBoxSpan(sw.lat, sw.lng, ne.lat, ne.lng);
      const next = stringsFromBBox(c);
      setBbox(next);
      setEditSource("corners");
      void onFetch(next);
    };

    return (
      <div className="flex flex-col gap-3">
        <div className="rounded-xl border border-slate-200/90 bg-slate-50/90 p-3 md:p-4 space-y-3 dark:border-white/10 dark:bg-white/[0.02]">
          <p className="text-[11px] text-slate-600 dark:text-white/45 leading-relaxed">
            <span className="text-[#4ade80]/90 font-medium">빠른 조회</span>: 중심 위·경도와 반경만
            정한 뒤 조회하면 됩니다. 아래 칩으로 반경을 고를 수 있고,{" "}
            {mapRef && onPickCenterOnMapChange ? (
              <>지도에서 직접 찍을 수도 있습니다.</>
            ) : (
              <>필요하면 위·경도를 직접 입력하세요.</>
            )}
          </p>

          {mapRef && onPickCenterOnMapChange && (
            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                variant="outline"
                className="h-8 border-slate-200 bg-white text-slate-800 hover:bg-slate-50 text-xs dark:border-white/20 dark:bg-white/5 dark:text-white/90 dark:hover:bg-white/10"
                disabled={loading || !mapReady || pickCenterOnMap}
                onClick={() => onPickCenterOnMapChange(true)}
                title={!mapReady ? "지도가 준비된 뒤 사용할 수 있습니다" : undefined}
              >
                지도에서 중심 찍기
              </Button>
              {pickCenterOnMap && (
                <>
                  <span className="text-[11px] text-amber-400/90">
                    지도에서 원하는 위치를 한 번 클릭하세요.
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    className="h-8 text-[11px] text-slate-500 hover:text-slate-900 dark:text-white/45 dark:hover:text-white/80"
                    onClick={() => onPickCenterOnMapChange(false)}
                  >
                    취소
                  </Button>
                </>
              )}
            </div>
          )}

          <div className="flex flex-wrap gap-2 items-center">
            {PRESETS.map(({ label, km }) => (
              <button
                key={label}
                type="button"
                onClick={() => {
                  setRadiusKm(String(km));
                  setEditSource("center");
                }}
                className="text-[11px] px-2.5 py-1 rounded-lg border border-slate-200 bg-white text-slate-600 hover:bg-slate-100 hover:text-slate-900 transition-colors dark:border-white/15 dark:bg-white/5 dark:text-white/70 dark:hover:bg-white/10 dark:hover:text-white/90"
              >
                반경 {label}
              </button>
            ))}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 md:gap-3 items-end">
            <Field
              label="중심 위도"
              value={displayCenterLat}
              onChange={(v) => {
                setCenterLat(v);
                setEditSource("center");
              }}
            />
            <Field
              label="중심 경도"
              value={displayCenterLng}
              onChange={(v) => {
                setCenterLng(v);
                setEditSource("center");
              }}
            />
            <Field
              label="반경 (km)"
              value={displayRadiusKm}
              onChange={(v) => {
                setRadiusKm(v);
                setEditSource("center");
              }}
            />
          </div>

          <details className="group border border-slate-200 rounded-lg bg-slate-100/80 dark:border-white/10 dark:bg-black/20">
            <summary className="cursor-pointer select-none text-[11px] text-slate-600 px-3 py-2 hover:text-slate-900 dark:text-white/50 dark:hover:text-white/70">
              고급: 남서·북동 모서리 직접 입력 (min/max 위·경도)
            </summary>
            <div className="px-3 pb-3 pt-1 grid grid-cols-2 md:grid-cols-4 gap-2">
              <Field
                label="min 위도"
                value={bbox.minLat}
                onChange={(v) => {
                  setBbox({ ...bbox, minLat: v });
                  setEditSource("corners");
                }}
              />
              <Field
                label="min 경도"
                value={bbox.minLng}
                onChange={(v) => {
                  setBbox({ ...bbox, minLng: v });
                  setEditSource("corners");
                }}
              />
              <Field
                label="max 위도"
                value={bbox.maxLat}
                onChange={(v) => {
                  setBbox({ ...bbox, maxLat: v });
                  setEditSource("corners");
                }}
              />
              <Field
                label="max 경도"
                value={bbox.maxLng}
                onChange={(v) => {
                  setBbox({ ...bbox, maxLng: v });
                  setEditSource("corners");
                }}
              />
            </div>
          </details>
        </div>

        <div className="flex flex-wrap gap-2 items-end">
          {mapRef && (
            <Button
              type="button"
              variant="outline"
              className="h-9 border-slate-200 bg-white text-slate-800 hover:bg-slate-50 dark:border-white/20 dark:bg-white/5 dark:text-white/90 dark:hover:bg-white/10"
              onClick={() => applyMapBounds()}
              disabled={loading || !mapReady}
              title={!mapReady ? "지도가 준비된 뒤 사용할 수 있습니다" : undefined}
            >
              지도에 보이는 영역으로 조회
            </Button>
          )}
          <Button type="button" onClick={() => void runFetch()} disabled={loading} className="h-9">
            {loading ? "불러오는 중…" : queryButtonLabel}
          </Button>
          {trailing}
        </div>
      </div>
    );
  },
);

export type { BBoxStrings };

function Field({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <div>
      <Label className="text-[10px] text-slate-500 dark:text-white/40">{label}</Label>
      <Input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="h-9 text-xs bg-white border-slate-200 font-mono dark:bg-white/5 dark:border-white/10"
      />
    </div>
  );
}
