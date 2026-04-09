// 관리자 — DB에 반영된 CCTV, 계단 간선(has_stair), 경사 간선·샘플을 Leaflet+밝은 베이스맵으로 표시 (네이버 API 미사용)

import { useCallback, useEffect, useRef, useState } from "react";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { spatialAPI } from "../api/client";
import {
  RegionQueryControls,
  type RegionQueryControlsHandle,
} from "../components/admin/RegionQueryControls";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import type { BBoxStrings } from "../lib/adminMapRegion";

type SafetyMapPayload = Awaited<ReturnType<typeof spatialAPI.getAdminSafetyMap>>["data"];

const ROW_CAP = 60;

function normalizeSafetyMapPayload(d: SafetyMapPayload): SafetyMapPayload {
  return {
    ...d,
    cctv: Array.isArray(d.cctv) ? d.cctv : [],
    security_lights: Array.isArray(d.security_lights) ? d.security_lights : [],
    stair_edges: Array.isArray(d.stair_edges) ? d.stair_edges : [],
    slope_edges: Array.isArray(d.slope_edges) ? d.slope_edges : [],
    slope_sample_points: Array.isArray(d.slope_sample_points) ? d.slope_sample_points : [],
  };
}

const DEFAULT_BBOX: BBoxStrings = {
  minLat: "37.48",
  minLng: "126.92",
  maxLat: "37.58",
  maxLng: "127.14",
};

export default function AdminSafetyMapPage() {
  const mapDivRef = useRef<HTMLDivElement>(null);
  const mapRef = useRef<L.Map | null>(null);
  const regionQueryRef = useRef<RegionQueryControlsHandle | null>(null);
  const [mapReady, setMapReady] = useState(false);
  const [pickCenterOnMap, setPickCenterOnMap] = useState(false);

  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false);
  const [data, setData] = useState<SafetyMapPayload | null>(null);

  const [bbox, setBbox] = useState<BBoxStrings>(() => ({ ...DEFAULT_BBOX }));
  const [limit, setLimit] = useState("15000");

  const [showCctv, setShowCctv] = useState(true);
  const [showStair, setShowStair] = useState(true);
  const [showSlopeEdge, setShowSlopeEdge] = useState(true);
  const [showSlopeSample, setShowSlopeSample] = useState(true);
  const [showLights, setShowLights] = useState(true);

  const fetchData = useCallback(
    async (box: BBoxStrings) => {
      setLoading(true);
      setErr("");
      try {
        const { data: d } = await spatialAPI.getAdminSafetyMap({
          min_lat: parseFloat(box.minLat),
          min_lng: parseFloat(box.minLng),
          max_lat: parseFloat(box.maxLat),
          max_lng: parseFloat(box.maxLng),
          limit: parseInt(limit, 10) || 15000,
        });
        setData(normalizeSafetyMapPayload(d));
      } catch (e: unknown) {
        const msg =
          (e as { response?: { data?: { error?: string } } })?.response?.data?.error ??
          "데이터를 불러오지 못했습니다";
        setErr(msg);
        setData(null);
      } finally {
        setLoading(false);
      }
    },
    [limit],
  );

  useEffect(() => {
    void fetchData(DEFAULT_BBOX);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 최초 1회만 기본 BBox로 조회
  }, []);

  useEffect(() => {
    if (!data) setPickCenterOnMap(false);
  }, [data]);

  useEffect(() => {
    const map = mapRef.current;
    if (!map || !pickCenterOnMap) return;
    const onClick = (e: L.LeafletMouseEvent) => {
      regionQueryRef.current?.applyCenterFromMap(e.latlng.lat, e.latlng.lng);
      setPickCenterOnMap(false);
    };
    map.on("click", onClick);
    const el = map.getContainer();
    const prev = el.style.cursor;
    el.style.cursor = "crosshair";
    return () => {
      map.off("click", onClick);
      el.style.cursor = prev;
    };
  }, [pickCenterOnMap, data]);

  useEffect(() => {
    if (!data || !mapDivRef.current) return;

    if (mapRef.current) {
      mapRef.current.remove();
      mapRef.current = null;
    }

    const map = L.map(mapDivRef.current, {
      scrollWheelZoom: true,
    });

    L.tileLayer("https://{s}.basemaps.cartocdn.com/light_all/{z}/{x}/{y}.png", {
      maxZoom: 20,
      attribution:
        '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> &copy; <a href="https://carto.com/attributions">CARTO</a>',
      subdomains: "abcd",
    }).addTo(map);

    const bounds = L.latLngBounds([data.min_lat, data.min_lng], [data.max_lat, data.max_lng]);
    map.fitBounds(bounds, { padding: [24, 24] });

    mapRef.current = map;
    setMapReady(true);

    const onResize = () => {
      map.invalidateSize();
    };
    window.addEventListener("resize", onResize);
    queueMicrotask(onResize);

    if (showCctv) {
      const g = L.layerGroup();
      for (const p of data.cctv) {
        L.circleMarker([p.lat, p.lng], {
          radius: 4,
          color: "#2563eb",
          fillColor: "#3b82f6",
          fillOpacity: 0.85,
          weight: 1,
        })
          .bindPopup(
            `<div style="font-size:12px"><b>CCTV</b><br/>${escapeHtml(p.purpose || "(목적 없음)")}</div>`,
          )
          .addTo(g);
      }
      g.addTo(map);
    }

    if (showLights) {
      const g = L.layerGroup();
      for (const p of data.security_lights) {
        L.circleMarker([p.lat, p.lng], {
          radius: 3,
          color: "#ca8a04",
          fillColor: "#facc15",
          fillOpacity: 0.88,
          weight: 1,
        })
          .bindPopup(
            `<div style="font-size:12px"><b>가로등·보안등</b><br/>${escapeHtml(p.install_type || "조명")}<br/>${escapeHtml(p.address || "—")}<br/><span style="opacity:.75">${escapeHtml(p.mgmt_org || "")}</span></div>`,
          )
          .addTo(g);
      }
      g.addTo(map);
    }

    if (showStair) {
      const g = L.layerGroup();
      for (const e of data.stair_edges) {
        L.polyline(
          [
            [e.a_lat, e.a_lng],
            [e.b_lat, e.b_lng],
          ],
          { color: "#dc2626", weight: 3, opacity: 0.9 },
        )
          .bindPopup(
            `<div style="font-size:12px"><b>계단 간선</b><br/><code>${escapeHtml(e.id)}</code></div>`,
          )
          .addTo(g);
      }
      g.addTo(map);
    }

    if (showSlopeEdge) {
      const g = L.layerGroup();
      for (const e of data.slope_edges) {
        L.polyline(
          [
            [e.a_lat, e.a_lng],
            [e.b_lat, e.b_lng],
          ],
          { color: "#ea580c", weight: 2, opacity: 0.85 },
        )
          .bindPopup(
            `<div style="font-size:12px"><b>경사 간선</b> slope_grade=${e.slope_grade?.toFixed?.(3) ?? e.slope_grade}<br/><code>${escapeHtml(e.id)}</code></div>`,
          )
          .addTo(g);
      }
      g.addTo(map);
    }

    if (showSlopeSample) {
      const g = L.layerGroup();
      for (const p of data.slope_sample_points) {
        L.circleMarker([p.lat, p.lng], {
          radius: 3,
          color: "#7c3aed",
          fillColor: "#a78bfa",
          fillOpacity: 0.9,
          weight: 1,
        })
          .bindPopup(
            `<div style="font-size:12px"><b>경사 샘플</b><br/>${p.slope_deg.toFixed(2)}°</div>`,
          )
          .addTo(g);
      }
      g.addTo(map);
    }

    return () => {
      window.removeEventListener("resize", onResize);
      setMapReady(false);
      map.remove();
      mapRef.current = null;
    };
  }, [data, showCctv, showLights, showStair, showSlopeEdge, showSlopeSample]);

  return (
    <div className="min-h-screen bg-slate-50 text-slate-800 dark:bg-[#0a0f1e] dark:text-white/90 p-4 md:p-6 flex flex-col gap-4">
      <div>
        <h1 className="text-lg font-semibold tracking-tight text-[#15803d] dark:text-[#4ade80]/90">
          안전 데이터 미리보기
        </h1>
        <p className="text-slate-600 dark:text-white/40 text-xs mt-1 max-w-2xl leading-relaxed">
          PostGIS에 적재된 CCTV 포인트,{" "}
          <code className="text-slate-800 bg-slate-200/80 px-1 rounded dark:bg-transparent dark:text-white/50">
            edges.has_stair
          </code>{" "}
          계단 구간,{" "}
          <code className="text-slate-800 bg-slate-200/80 px-1 rounded dark:bg-transparent dark:text-white/50">
            edges.slope_grade
          </code>{" "}
          경사 구간,
          <code className="text-slate-800 bg-slate-200/80 px-1 rounded dark:bg-transparent dark:text-white/50">
            {" "}
            security_lights
          </code>{" "}
          가로등·보안등,
          <code className="text-slate-800 bg-slate-200/80 px-1 rounded dark:bg-transparent dark:text-white/50">
            {" "}
            slope_samples
          </code>{" "}
          점을 밝은 단색 베이스맵(OSM·CARTO Light) 위에 표시합니다. 네이버 지도 API는 사용하지 않습니다.
          아래에서{" "}
          <strong className="text-slate-900 dark:text-white/55">지도에서 중심 찍기</strong>·중심·반경·지도가
          뜬 뒤 <strong className="text-slate-900 dark:text-white/55">지도에 보이는 영역으로 조회</strong>를
          쓸 수 있습니다.
        </p>
        <p className="text-slate-600 dark:text-white/35 text-[11px] mt-2 max-w-2xl leading-relaxed">
          표시 건수는{" "}
          <strong className="text-slate-900 dark:text-white/55">입력한 위·경도 박스 안</strong>에 있는
          행이며,{" "}
          <strong className="text-slate-900 dark:text-white/55">
            레이어(CCTV / 가로등 / …)마다 같은 limit
          </strong>
          까지 잘립니다. 같은 구역에서도{" "}
          <strong className="text-slate-900 dark:text-white/55">
            가로등·보안등이 CCTV보다 훨씬 많은 것이 일반적
          </strong>
          이라 숫자 비율이 크게 벌어질 수 있습니다.
        </p>
        <p className="text-amber-900/80 dark:text-amber-400/50 text-[11px] mt-2 max-w-2xl leading-relaxed border border-amber-500/25 dark:border-amber-500/15 rounded-lg px-3 py-2 bg-amber-100/80 dark:bg-amber-500/5">
          CCTV이 0건이면{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            cctv_points
          </code>{" "}
          테이블이 비어 있거나, 입력한 위·경도 범위 안에 포인트가 없는 경우입니다. OSM 시드 후{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            last-mile-backend
          </code>
          에서{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            ./scripts/import_songpa_safety.sh
          </code>{" "}
          로 송파 CSV(CCTV·조명)를 넣거나, 서울 전역 데이터는{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            import_seoul_safety_data.sh
          </code>{" "}
          로 적재하세요. (기존 DB는 볼륨을 새로 만들거나{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            00_create_safety_tables.sql
          </code>{" "}
          을 한 번 실행해야 테이블이 생길 수 있습니다.){" "}
          <strong className="text-amber-950 dark:text-amber-200/40">경사 간선</strong>은 OSM 시드만 하면{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            slope_grade
          </code>
          가 0이라 안 보입니다.{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            slope_latlng_samples.json
          </code>{" "}
          임포트(
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            import_slope_json
          </code>{" "}
          또는 시드 파이프라인 [3/3]) 후{" "}
          <code className="text-amber-950 bg-amber-200/60 px-1 rounded dark:bg-transparent dark:text-white/45">
            edges.slope_grade
          </code>
          가 채워져야 합니다.
        </p>
      </div>

      {err && (
        <div className="text-red-400/90 text-sm border border-red-500/30 rounded-lg px-3 py-2 bg-red-500/10">
          {err}
        </div>
      )}

      <RegionQueryControls
        ref={regionQueryRef}
        bbox={bbox}
        setBbox={setBbox}
        onFetch={(b) => void fetchData(b)}
        loading={loading}
        mapRef={mapRef}
        mapReady={mapReady}
        pickCenterOnMap={pickCenterOnMap}
        onPickCenterOnMapChange={setPickCenterOnMap}
        trailing={
          <div className="w-28">
            <Label className="text-[10px] text-slate-500 dark:text-white/40">limit (레이어별)</Label>
            <Input
              value={limit}
              onChange={(e) => setLimit(e.target.value)}
              className="h-9 text-xs bg-white border-slate-200 dark:bg-white/5 dark:border-white/10"
            />
          </div>
        }
      />

      {data && data.limit > 0 && (
        <p className="text-[11px] text-slate-600 dark:text-white/45">
          적용 limit:{" "}
          <span className="font-mono text-slate-800 dark:text-white/60">{data.limit}</span>
          {(data.cctv.length >= data.limit ||
            data.security_lights.length >= data.limit ||
            data.stair_edges.length >= data.limit ||
            data.slope_edges.length >= data.limit ||
            data.slope_sample_points.length >= data.limit) && (
            <span className="text-amber-400/80 ml-2">
              — 어떤 레이어는 상한에 도달했을 수 있습니다. limit을 늘리거나 박스를 나눠 조회해
              보세요.
            </span>
          )}
        </p>
      )}

      <div className="flex flex-wrap gap-4 text-xs text-slate-700 dark:text-white/60">
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showCctv}
            onChange={(e) => setShowCctv(e.target.checked)}
          />
          <span className="text-[#3b82f6]">■</span> CCTV ({data?.cctv?.length ?? 0})
        </label>
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showLights}
            onChange={(e) => setShowLights(e.target.checked)}
          />
          <span className="text-[#facc15]">■</span> 가로등·보안등 (
          {data?.security_lights?.length ?? 0})
        </label>
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showStair}
            onChange={(e) => setShowStair(e.target.checked)}
          />
          <span className="text-[#dc2626]">■</span> 계단 간선 ({data?.stair_edges?.length ?? 0})
        </label>
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showSlopeEdge}
            onChange={(e) => setShowSlopeEdge(e.target.checked)}
          />
          <span className="text-[#ea580c]">■</span> 경사 간선 ({data?.slope_edges?.length ?? 0})
        </label>
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showSlopeSample}
            onChange={(e) => setShowSlopeSample(e.target.checked)}
          />
          <span className="text-[#a78bfa]">■</span> 경사 샘플 (
          {data?.slope_sample_points?.length ?? 0})
        </label>
      </div>

      <div
        ref={mapDivRef}
        className="w-full min-h-[240px] h-[min(55vh,520px)] max-md:h-[min(52dvh,520px)] rounded-xl border border-neutral-300/50 bg-[#ebebeb] overflow-hidden z-0 [&_.leaflet-control-attribution]:bg-white/90 [&_.leaflet-control-attribution]:text-neutral-600 [&_.leaflet-control-attribution]:text-[10px]"
      />

      {data && (
        <div className="space-y-6 text-xs">
          <TableBlock
            title="CCTV (상위 행만)"
            cols={["위도", "경도", "목적"]}
            rows={data.cctv
              .slice(0, ROW_CAP)
              .map((p) => [p.lat.toFixed(6), p.lng.toFixed(6), p.purpose || "—"])}
          />
          <TableBlock
            title="가로등·보안등 (상위 행만)"
            cols={["위도", "경도", "설치유형", "주소", "관리기관"]}
            rows={data.security_lights
              .slice(0, ROW_CAP)
              .map((p) => [
                p.lat.toFixed(6),
                p.lng.toFixed(6),
                p.install_type || "—",
                p.address || "—",
                p.mgmt_org || "—",
              ])}
          />
          <TableBlock
            title="계단 간선 (상위 행만)"
            cols={["id", "a_lat", "a_lng", "b_lat", "b_lng"]}
            rows={data.stair_edges
              .slice(0, ROW_CAP)
              .map((e) => [
                e.id,
                e.a_lat.toFixed(5),
                e.a_lng.toFixed(5),
                e.b_lat.toFixed(5),
                e.b_lng.toFixed(5),
              ])}
          />
          <TableBlock
            title="경사 간선 (상위 행만)"
            cols={["id", "slope_grade", "a_lat", "a_lng", "b_lat", "b_lng"]}
            rows={data.slope_edges
              .slice(0, ROW_CAP)
              .map((e) => [
                e.id,
                String(e.slope_grade?.toFixed(3) ?? ""),
                e.a_lat.toFixed(5),
                e.a_lng.toFixed(5),
                e.b_lat.toFixed(5),
                e.b_lng.toFixed(5),
              ])}
          />
          <TableBlock
            title="경사 샘플 점 (상위 행만)"
            cols={["위도", "경도", "slope_deg"]}
            rows={data.slope_sample_points
              .slice(0, ROW_CAP)
              .map((p) => [p.lat.toFixed(6), p.lng.toFixed(6), p.slope_deg.toFixed(2)])}
          />
        </div>
      )}
    </div>
  );
}

function TableBlock({ title, cols, rows }: { title: string; cols: string[]; rows: string[][] }) {
  return (
    <div>
      <h2 className="text-slate-500 dark:text-white/50 text-[11px] tracking-widest mb-2">{title}</h2>
      <div className="overflow-x-auto rounded-lg border border-slate-200 dark:border-white/10 bg-white dark:bg-transparent">
        <table className="w-full border-collapse text-left">
          <thead>
            <tr className="bg-slate-100 text-slate-600 dark:bg-white/5 dark:text-white/45">
              {cols.map((c) => (
                <th key={c} className="px-2 py-1.5 font-medium whitespace-nowrap">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 ? (
              <tr>
                <td
                  colSpan={cols.length}
                  className="px-2 py-3 text-slate-500 dark:text-white/30 italic"
                >
                  행 없음
                </td>
              </tr>
            ) : (
              rows.map((r, i) => (
                <tr
                  key={i}
                  className="border-t border-slate-200 hover:bg-slate-50 dark:border-white/5 dark:hover:bg-white/[0.03]"
                >
                  {r.map((cell, j) => (
                    <td
                      key={j}
                      className="px-2 py-1 text-slate-800 dark:text-white/70 font-mono text-[11px]"
                    >
                      {cell}
                    </td>
                  ))}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}
