// src/pages/RoutePage.tsx
// Last Mile — 경로 찾기 페이지
//
// 기능:
//   - 출발지 / 도착지 장소 검색 (spatial/search)
//   - 가중치 슬라이더 (0~3 레벨)
//   - navigation/route 호출 → 3종 경로 결과 표시
//   - react-naver-maps로 Polyline 렌더링

import { useState, useCallback, useEffect, useRef } from "react";
import { navigationAPI, spatialAPI } from "../api/client";
import { useAuth } from "../App";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import { Slider } from "../components/ui/slider";
import { Card } from "../components/ui/card";

// ── 타입 ────────────────────────────────────────────────────────

interface Place {
  name: string;
  address: string;
  lat: number;
  lng: number;
}

interface RouteResult {
  type: "fastest" | "balanced" | "safe";
  label: string;
  color: string;
  coordinates: [number, number][];
  distance_meters: number;
  estimated_minutes: number;
  detour_index: number;
}

interface WeightConfig {
  key: string;
  label: string;
  desc: string;
  icon: string;
}

const WEIGHT_CONFIGS: WeightConfig[] = [
  { key: "stair_avoidance",  label: "계단 회피",   desc: "경사로 우선",      icon: "⊟" },
  { key: "slope_avoidance",  label: "오르막 회피", desc: "평탄한 경로 우선", icon: "⊿" },
  { key: "safety_priority",  label: "안심 경로",   desc: "가로등·CCTV 우선", icon: "◉" },
  { key: "main_road_prefer", label: "대로 우선",   desc: "넓은 도로 우선",   icon: "◎" },
];

const LEVEL_LABELS = ["OFF", "하", "중", "상"];
const LEVEL_COLORS = [
  "text-white/20",
  "text-[#4ade80]/60",
  "text-[#4ade80]",
  "text-[#86efac]",
];

const ROUTE_TYPES: Pick<RouteResult, "type" | "label" | "color">[] = [
  { type: "fastest",  label: "최단 경로",   color: "#60a5fa" },
  { type: "balanced", label: "균형 경로",   color: "#4ade80" },
  { type: "safe",     label: "안심 경로",   color: "#f472b6" },
];

// ── 컴포넌트 ────────────────────────────────────────────────────

export default function RoutePage() {
  const { preferences } = useAuth();

  // 검색 응답 레이스 방지용 (가장 마지막 요청만 결과 반영)
  const originSearchSeq = useRef(0);
  const destSearchSeq = useRef(0);
  const originAbortRef = useRef<AbortController | null>(null);
  const destAbortRef = useRef<AbortController | null>(null);
  const originDebounceRef = useRef<number | null>(null);
  const destDebounceRef = useRef<number | null>(null);

  // 장소 검색
  const [originQuery, setOriginQuery]       = useState("");
  const [destQuery, setDestQuery]           = useState("");
  const [origin, setOrigin]                 = useState<Place | null>(null);
  const [destination, setDestination]       = useState<Place | null>(null);
  const [originResults, setOriginResults]   = useState<Place[]>([]);
  const [destResults, setDestResults]       = useState<Place[]>([]);

  // 가중치
  const [weights, setWeights] = useState<Record<string, number>>({
    // 기본 1: 균형 경로에서 계단·오르막 회피가 체감되도록 (0이면 백엔드 기본 난이도만 적용)
    stair_avoidance: preferences?.stair_avoidance ?? 1,
    slope_avoidance: preferences?.slope_avoidance ?? 1,
    safety_priority: preferences?.safety_priority ?? 0,
    main_road_prefer: preferences?.main_road_prefer ?? 0,
  });

  // 경로 결과
  const [routes, setRoutes]         = useState<RouteResult[]>([]);
  const [selectedRoute, setSelectedRoute] = useState<RouteResult | null>(null);
  const [loading, setLoading]       = useState(false);
  const [error, setError]           = useState("");

  // 지도 ref
  const mapRef = useRef<HTMLDivElement>(null);
  const naverMapRef = useRef<naver.maps.Map | null>(null);
  const polylinesRef = useRef<naver.maps.Polyline[]>([]);

// ── 네이버 지도 초기화 ────────────────────────────────────────
useEffect(() => {
  if (naverMapRef.current) return;

  const initMap = () => {
    if (!mapRef.current || naverMapRef.current) return;
    naverMapRef.current = new window.naver.maps.Map(mapRef.current, {
      center: new window.naver.maps.LatLng(37.5665, 126.978),
      zoom: 14,
      mapTypeControl: false,
      scaleControl: false,
    });
  };

  if (typeof window.naver !== "undefined") {
    initMap();
  } else {
    const interval = setInterval(() => {
      if (typeof window.naver !== "undefined") {
        clearInterval(interval);
        initMap();
      }
    }, 100);
    return () => clearInterval(interval);
  }
}, []);

  // ── 경로 Polyline 렌더링 ──────────────────────────────────────
  useEffect(() => {
    if (!naverMapRef.current) return;

    // 기존 폴리라인 제거
    polylinesRef.current.forEach((p) => p.setMap(null));
    polylinesRef.current = [];

    routes.forEach((route) => {
      const path = route.coordinates.map(
        ([lat, lng]) => new window.naver.maps.LatLng(lat, lng)
      );

      const isSelected = selectedRoute?.type === route.type;
      const polyline = new window.naver.maps.Polyline({
        map: naverMapRef.current!,
        path,
        strokeColor: route.color,
        strokeWeight: isSelected ? 5 : 3,
        strokeOpacity: isSelected ? 1 : 0.4,
        strokeStyle: "solid",
      });

      polylinesRef.current.push(polyline);
    });

    // 선택된 경로로 지도 중심 이동
    if (selectedRoute?.coordinates.length) {
      const [lat, lng] = selectedRoute.coordinates[0];
      naverMapRef.current.setCenter(new window.naver.maps.LatLng(lat, lng));
    }
  }, [routes, selectedRoute]);

  // ── 장소 검색 ─────────────────────────────────────────────────
  const searchPlaces = useCallback(async (query: string, isOrigin: boolean) => {
    const trimmed = query.trim();
    if (trimmed.length < 2) {
      if (isOrigin) setOriginResults([]);
      else setDestResults([]);
      return;
    }

    const seqRef = isOrigin ? originSearchSeq : destSearchSeq;
    const abortRef = isOrigin ? originAbortRef : destAbortRef;
    const debounceRef = isOrigin ? originDebounceRef : destDebounceRef;

    const mySeq = ++seqRef.current;
    if (debounceRef.current) window.clearTimeout(debounceRef.current);

    debounceRef.current = window.setTimeout(async () => {
      abortRef.current?.abort();
      const controller = new AbortController();
      abortRef.current = controller;

      try {
        const { data } = await spatialAPI.search(trimmed, {
          signal: controller.signal,
        });
        if (seqRef.current !== mySeq) return;
        // 네이버 Local Search mapx/mapy는 보통 WGS84*1e7 정수로 내려온다.
        // 환경에 따라 TM128으로 오해하기 쉬우므로 둘 다 처리한다.
        const toLatLng = (x: number, y: number) =>
          new Promise<{ lat: number; lng: number }>((resolve, reject) => {
            try {
              // case 1) WGS84 * 1e7
              if (x > 1000 && y > 1000) {
                resolve({ lat: y / 1e7, lng: x / 1e7 });
                return;
              }

              // case 2) TM128 (requires Maps JS)
              if (typeof window.naver === "undefined") {
                reject(new Error("naver maps not loaded"));
                return;
              }

              // 환경에 따라 TM128Coord 타입이 없을 수 있어 Point로 폴백한다.
              const maps = window.naver.maps as unknown as {
                TM128Coord?: new (x: number, y: number) => unknown;
                Point: new (x: number, y: number) => unknown;
                TransCoord: {
                  fromTM128ToLatLng: (tm: unknown, cb: (latlng: naver.maps.LatLng) => void) => void;
                };
              };

              const tm =
                typeof maps.TM128Coord === "function"
                  ? new maps.TM128Coord(x, y)
                  : new maps.Point(x, y);

              maps.TransCoord.fromTM128ToLatLng(tm, (latlng) => {
                resolve({ lat: latlng.lat(), lng: latlng.lng() });
              });
            } catch (e) {
              reject(e);
            }
          });

        const places: Place[] = await Promise.all(
          (data.results ?? []).map(async (r) => {
            // tm128_x/y가 있으면 그걸 우선 변환
            if (typeof r.tm128_x === "number" && typeof r.tm128_y === "number") {
              try {
                const { lat, lng } = await toLatLng(r.tm128_x, r.tm128_y);
                return { name: r.title, address: r.address, lat, lng };
              } catch {
                // fallback
              }
            }
            return { name: r.title, address: r.address, lat: r.lat, lng: r.lng };
          })
        );
        if (isOrigin) setOriginResults(places);
        else setDestResults(places);
      } catch (e: unknown) {
        // AbortError는 무시
        if ((e as { name?: string })?.name === "CanceledError") return;
      }
    }, 200);
  }, []);

  // 마지막으로 서버에 보내서 성공한 가중치(JSON). null이면 아직 ‘경로 찾기’ 전 → 슬라이더만으로는 요청 안 함.
  const lastFetchedWeightsRef = useRef<string | null>(null);
  const routeReqSeq = useRef(0);

  useEffect(() => {
    lastFetchedWeightsRef.current = null;
    routeReqSeq.current += 1;
    setLoading(false);
  }, [origin?.lat, origin?.lng, destination?.lat, destination?.lng]);

  const runRouteRequest = useCallback(
    async (opts: { resetVisual: boolean }) => {
      if (!origin || !destination) return;
      const seq = (routeReqSeq.current += 1);

      if (opts.resetVisual) {
        setError("");
        setRoutes([]);
        setSelectedRoute(null);
      }

      setLoading(true);
      try {
        const { data } = await navigationAPI.getRoute(
          { lat: origin.lat, lng: origin.lng },
          { lat: destination.lat, lng: destination.lng },
          weights
        );

        if (seq !== routeReqSeq.current) return;

        const raw = data as unknown as {
          shortest: { path: { lat: number; lng: number }[]; total_distance_meters: number; detour_index: number };
          balanced: { path: { lat: number; lng: number }[]; total_distance_meters: number; detour_index: number };
          safe: { path: { lat: number; lng: number }[]; total_distance_meters: number; detour_index: number };
        };

        const enriched: RouteResult[] = [
          { ...ROUTE_TYPES[0], coordinates: raw.shortest.path.map((p) => [p.lat, p.lng] as [number, number]), distance_meters: raw.shortest.total_distance_meters, detour_index: raw.shortest.detour_index, estimated_minutes: Math.ceil(raw.shortest.total_distance_meters / 67) },
          { ...ROUTE_TYPES[1], coordinates: raw.balanced.path.map((p) => [p.lat, p.lng] as [number, number]), distance_meters: raw.balanced.total_distance_meters, detour_index: raw.balanced.detour_index, estimated_minutes: Math.ceil(raw.balanced.total_distance_meters / 67) },
          { ...ROUTE_TYPES[2], coordinates: raw.safe.path.map((p) => [p.lat, p.lng] as [number, number]), distance_meters: raw.safe.total_distance_meters, detour_index: raw.safe.detour_index, estimated_minutes: Math.ceil(raw.safe.total_distance_meters / 67) },
        ];
        setRoutes(enriched);
        setSelectedRoute(enriched[1]);
        lastFetchedWeightsRef.current = JSON.stringify(weights);
      } catch (err: unknown) {
        if (seq !== routeReqSeq.current) return;
        setError(
          (err as { response?: { data?: { error?: string } } })?.response?.data
            ?.error ?? "경로를 찾지 못했습니다"
        );
      } finally {
        if (seq === routeReqSeq.current) setLoading(false);
      }
    },
    [origin, destination, weights]
  );

  const handleFindRoute = useCallback(() => {
    if (!origin || !destination) {
      setError("출발지와 도착지를 모두 선택해주세요");
      return;
    }
    void runRouteRequest({ resetVisual: true });
  }, [origin, destination, runRouteRequest]);

  // 이미 경로를 한 번 받은 뒤 슬라이더만 바꾼 경우 자동 재요청 (균형·안심이 새 가중치를 쓰도록)
  useEffect(() => {
    if (!origin || !destination) return;
    if (lastFetchedWeightsRef.current === null) return;
    const serialized = JSON.stringify(weights);
    if (serialized === lastFetchedWeightsRef.current) return;

    const id = window.setTimeout(() => {
      void runRouteRequest({ resetVisual: false });
    }, 480);
    return () => window.clearTimeout(id);
  }, [weights, origin, destination, runRouteRequest]);

  return (
    <div className="h-screen flex flex-col md:flex-row bg-[hsl(var(--background))]">
      {/* ── 좌측 패널 ── */}
      <aside className="w-full md:w-80 flex-shrink-0 flex flex-col border-r border-white/10 overflow-y-auto">
        <div className="p-6 border-b border-white/5">
          <h2 className="text-white/60 text-xs tracking-[0.3em] mb-4">
            경로 찾기
          </h2>

          {/* 출발지 검색 */}
          <SearchField
            label="출발지"
            query={originQuery}
            selected={origin}
            results={originResults}
            onChange={(q) => {
              setOriginQuery(q);
              setOrigin(null);
              searchPlaces(q, true);
            }}
            onSelect={(p) => {
              setOrigin(p);
              setOriginQuery(p.name);
              setOriginResults([]);
            }}
            placeholder="장소 또는 주소 검색"
          />

          {/* 도착지 검색 */}
          <div className="mt-3">
            <SearchField
              label="도착지"
              query={destQuery}
              selected={destination}
              results={destResults}
              onChange={(q) => {
                setDestQuery(q);
                setDestination(null);
                searchPlaces(q, false);
              }}
              onSelect={(p) => {
                setDestination(p);
                setDestQuery(p.name);
                setDestResults([]);
              }}
              placeholder="장소 또는 주소 검색"
            />
          </div>
        </div>

        {/* 가중치 슬라이더 */}
        <div className="p-6 border-b border-white/5">
          <p className="text-white/30 text-xs tracking-widest mb-1">
            회피 / 선호 강도
          </p>
          <p className="text-white/20 text-[10px] mb-3 leading-relaxed">
            경로를 이미 찾은 뒤에는 슬라이더를 바꾸면 잠시 후 자동으로 다시 계산됩니다.
            균형·안심에 반영되며, 최단은 항상 거리만 봅니다. 구간에 계단/경사 데이터가 거의 없으면 선이 비슷해 보일 수 있습니다.
          </p>
          <div className="flex flex-col gap-4">
            {WEIGHT_CONFIGS.map(({ key, label, desc, icon }) => (
              <div key={key}>
                <div className="flex items-center justify-between mb-2">
                  <div className="flex items-center gap-2">
                    <span className="text-white/40 text-xs">{icon}</span>
                    <span className="text-white/70 text-xs">{label}</span>
                  </div>
                  <span
                    className={`text-xs font-bold ${LEVEL_COLORS[weights[key] ?? 0]}`}
                  >
                    {LEVEL_LABELS[weights[key] ?? 0]}
                  </span>
                </div>
                <Slider
                  min={0}
                  max={3}
                  step={1}
                  value={[weights[key] ?? 0]}
                  onValueChange={(v) =>
                    setWeights((prev) => ({ ...prev, [key]: v[0] ?? 0 }))
                  }
                />
                <p className="text-white/20 text-[10px] mt-1">{desc}</p>
              </div>
            ))}
          </div>
        </div>

        {/* 찾기 버튼 */}
        <div className="p-6">
          {error && (
            <p className="text-red-400/70 text-xs mb-3 border border-red-500/20 bg-red-500/5 rounded-lg px-3 py-2">
              {error}
            </p>
          )}
          <Button
            onClick={handleFindRoute}
            disabled={loading}
            className="w-full tracking-widest py-6 rounded-xl"
          >
            {loading ? (
              <span className="inline-flex items-center gap-2">
                <span className="w-3 h-3 border-2 border-primary-foreground/30 border-t-primary-foreground rounded-full animate-spin" />
                경로 계산 중...
              </span>
            ) : (
              "경로 찾기 →"
            )}
          </Button>
        </div>

        {/* 경로 결과 카드 */}
        {routes.length > 0 && (
          <div className="px-6 pb-6 flex flex-col gap-2">
            <p className="text-white/30 text-xs tracking-widest mb-2">
              경로 결과
            </p>
            {routes.map((route) => (
              <button
                key={route.type}
                onClick={() => setSelectedRoute(route)}
                className={`w-full text-left ${
                  selectedRoute?.type === route.type
                    ? "ring-1 ring-white/20"
                    : "hover:ring-1 hover:ring-white/10"
                }`}
              >
                <Card className="p-4">
                  <div className="flex items-center justify-between mb-1">
                    <span
                      className="text-xs font-bold"
                      style={{ color: route.color }}
                    >
                      {route.label}
                    </span>
                    <span className="text-white/40 text-xs">
                      {route.estimated_minutes}분
                    </span>
                  </div>
                  <div className="flex items-center gap-3 text-[10px] text-white/30">
                    <span>{(route.distance_meters / 1000).toFixed(2)} km</span>
                    <span>우회율 ×{route.detour_index?.toFixed(2) ?? "-"}</span>
                  </div>
                </Card>
              </button>
            ))}
          </div>
        )}
      </aside>

      {/* ── 지도 영역 ── */}
      <div className="flex-1 relative">
        <div ref={mapRef} className="w-full h-full" />

        {/* 지도 로드 전 안내 */}
        {typeof window.naver === "undefined" && (
          <div className="absolute inset-0 flex items-center justify-center bg-[#0a0f1e]/90">
            <div className="text-center">
              <div className="text-[#4ade80]/30 text-4xl mb-4">◈</div>
              <p className="text-white/30 text-xs tracking-widest">
                네이버 지도를 불러오는 중...
              </p>
              <p className="text-white/20 text-[10px] mt-2">
                VITE_NAVER_MAP_CLIENT_ID 환경변수를 설정해주세요
              </p>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

// ── 장소 검색 필드 컴포넌트 ──────────────────────────────────────

function SearchField({
  label, query, selected, results, onChange, onSelect, placeholder,
}: {
  label: string;
  query: string;
  selected: Place | null;
  results: Place[];
  onChange: (q: string) => void;
  onSelect: (p: Place) => void;
  placeholder?: string;
}) {
  return (
    <div className="relative">
      <Label className="block text-white/30 text-[10px] tracking-widest mb-1.5">
        {label}
      </Label>
      <div className="relative">
        <span className="text-white/30 text-xs">
          {selected ? "◉" : "○"}
        </span>
        <Input
          type="text"
          value={query}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className={selected ? "border-[#4ade80]/40" : "border-white/10"}
        />
      </div>

      {/* 검색 결과 드롭다운 */}
      {results.length > 0 && (
        <div className="absolute top-full left-0 right-0 z-50 mt-1 bg-[#111827] border border-white/10 rounded-lg overflow-hidden shadow-xl">
          {results.slice(0, 5).map((place, index) => (
            <button
              key={`${place.lat}-${place.lng}-${index}`}
              onMouseDown={(e) => {
                e.preventDefault(); // onBlur 발생 전에 선택 처리
                onSelect(place);
            }}
              className="w-full text-left px-4 py-3 text-xs text-white/60 hover:bg-white/5 hover:text-white transition-all border-b border-white/5 last:border-0"
            >
                <div className="flex flex-col gap-0.5">
    <span>
      <span className="text-[#4ade80]/60 mr-2">◎</span>
      {place.name}
    </span>
    {place.address && (
      <span className="text-white/25 text-[10px] pl-5">{place.address}</span>
    )}
  </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}