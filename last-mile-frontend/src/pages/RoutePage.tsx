// src/pages/RoutePage.tsx
// Last Mile — 경로 찾기 페이지
//
// 기능:
//   - 출발지 / 도착지 장소 검색 (spatial/search)
//   - 가중치 슬라이더 (0~3 레벨)
//   - navigation/route 호출 → 3종 경로 결과 표시
//   - react-naver-maps로 Polyline 렌더링

import { useState, useCallback, useEffect, useRef, useMemo } from "react";
import { navigationAPI, spatialAPI } from "../api/client";
import { loadNaverMapScript } from "../lib/loadNaverMapScript";
import { useAuth } from "../auth/AuthContext";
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
  type: "fastest" | "balanced" | "safe" | "custom";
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
  { key: "stair_avoidance", label: "계단 회피", desc: "경사로 우선", icon: "⊟" },
  { key: "slope_avoidance", label: "오르막 회피", desc: "평탄한 경로 우선", icon: "⊿" },
  { key: "safety_priority", label: "안심 경로", desc: "가로등·CCTV 우선", icon: "◉" },
  { key: "main_road_prefer", label: "대로 우선", desc: "넓은 도로 우선", icon: "◎" },
];

const LEVEL_LABELS = ["OFF", "하", "중", "상"];
const LEVEL_COLORS = [
  "text-slate-400 dark:text-white/20",
  "text-[#4ade80]/60",
  "text-[#16a34a] dark:text-[#4ade80]",
  "text-[#22c55e] dark:text-[#86efac]",
];

const DEFAULT_STRIDE_METERS = 0.75; // 성인 평균 보폭(대략)

function estimateSteps(distanceMeters: number, strideMeters = DEFAULT_STRIDE_METERS): number {
  if (!Number.isFinite(distanceMeters) || distanceMeters <= 0) return 0;
  if (!Number.isFinite(strideMeters) || strideMeters <= 0) return 0;
  return Math.round(distanceMeters / strideMeters);
}

const ROUTE_TYPES: Pick<RouteResult, "type" | "label" | "color">[] = [
  { type: "fastest", label: "최단 경로", color: "#3b82f6" }, // 파란색
  { type: "balanced", label: "균형 경로", color: "#22c55e" }, // 초록색
  { type: "safe", label: "안심 경로", color: "#ec4899" }, // 분홍색
  { type: "custom", label: "커스텀 경로", color: "#f59e0b" }, // 주황색
];

// 경로 좌표를 보간해서 “곡선처럼” 보이게 만든다.
// Naver 지도 Polyline은 기본적으로 점을 직선으로 연결하므로,
// Catmull-Rom 스플라인을 이용해 보간점을 생성한다.
function catmullRom(p0: number, p1: number, p2: number, p3: number, t: number) {
  return (
    0.5 *
    (2 * p1 +
      (-p0 + p2) * t +
      (2 * p0 - 5 * p1 + 4 * p2 - p3) * t * t +
      (-p0 + 3 * p1 - 3 * p2 + p3) * t * t * t)
  );
}

/** 원본 꼭짓점이 많을 때 균등 샘플링 — 항상 출발/도착 정확히 유지 */
function decimateCoords(coords: [number, number][], maxVertices: number): [number, number][] {
  if (coords.length <= maxVertices || maxVertices < 2) return coords;
  const n = coords.length;
  const out: [number, number][] = [];
  for (let k = 0; k < maxVertices; k++) {
    const idx = Math.round((k / (maxVertices - 1)) * (n - 1));
    out.push(coords[idx]!);
  }
  out[0] = coords[0]!;
  out[out.length - 1] = coords[n - 1]!;
  return out;
}

function smoothRoute(
  coords: [number, number][],
  segmentsPerEdge = 5,
  maxPoints = 900,
): [number, number][] {
  if (coords.length < 3) return coords;

  const out: [number, number][] = [];
  out.push(coords[0]!);
  const last = coords[coords.length - 1]!;

  for (let i = 0; i < coords.length - 1; i++) {
    if (out.length >= maxPoints) break;

    const p0 = coords[Math.max(0, i - 1)]!;
    const p1 = coords[i]!;
    const p2 = coords[i + 1]!;
    const p3 = coords[Math.min(coords.length - 1, i + 2)]!;

    // i 경계에서 out의 마지막 점(p1)을 중복으로 넣지 않기 위해 j=1부터 시작한다.
    for (let j = 1; j <= segmentsPerEdge; j++) {
      if (out.length >= maxPoints) break;
      const t = j / segmentsPerEdge;
      const lat = catmullRom(p0[0], p1[0], p2[0], p3[0], t);
      const lng = catmullRom(p0[1], p1[1], p2[1], p3[1], t);
      out.push([lat, lng]);
    }
  }

  // 상한에 걸려 중간에서 끊기면 도착지가 빠져 “끊긴 경로”로 보인다 → 도착은 항상 반영
  const lastOut = out[out.length - 1]!;
  const sameAsLast =
    Math.abs(lastOut[0] - last[0]) < 1e-10 && Math.abs(lastOut[1] - last[1]) < 1e-10;
  if (!sameAsLast) {
    if (out.length >= maxPoints) {
      out[out.length - 1] = last;
    } else {
      out.push(last);
    }
  }

  return out;
}

/** 네이버 역지오코딩 응답 → Place (index.html에 submodules=geocoder 필요) */
function placeFromReverseGeocode(lat: number, lng: number, response: unknown): Place {
  const coordLine = `${lat.toFixed(5)}, ${lng.toFixed(5)}`;
  const r = response as {
    v2?: {
      status?: string;
      addresses?: Array<{ roadAddress?: string; jibunAddress?: string }>;
    };
    result?: {
      items?: Array<{ address?: string; isRoadAddress?: boolean }>;
    };
  };

  const firstV2 = r?.v2?.addresses?.[0];
  const roadV2 = firstV2?.roadAddress?.trim() ?? "";
  const jibunV2 = firstV2?.jibunAddress?.trim() ?? "";
  if (roadV2 || jibunV2) {
    const parts = [roadV2, jibunV2].filter((x, i, a) => x && a.indexOf(x) === i);
    const combined = parts.join(" · ");
    const primary = roadV2 || jibunV2;
    return {
      name: primary || "지도에서 선택한 위치",
      address: combined || coordLine,
      lat,
      lng,
    };
  }

  const items = r?.result?.items;
  if (items && items.length > 0) {
    const roadItem = items.find((i) => i.isRoadAddress);
    const lotItem = items.find((i) => !i.isRoadAddress);
    const road = roadItem?.address?.trim() ?? "";
    const jibun = lotItem?.address?.trim() ?? "";
    const parts = [road, jibun].filter((x, i, a) => x && a.indexOf(x) === i);
    const combined = parts.join(" · ");
    const primary = road || jibun || items[0]!.address?.trim() || "";
    return {
      name: primary || "지도에서 선택한 위치",
      address: combined || primary || coordLine,
      lat,
      lng,
    };
  }

  return {
    name: "지도에서 선택한 위치",
    address: coordLine,
    lat,
    lng,
  };
}

function reverseGeocodeToPlace(lat: number, lng: number): Promise<Place> {
  return new Promise((resolve) => {
    if (typeof window.naver === "undefined") {
      resolve({
        name: "지도에서 선택한 위치",
        address: `${lat.toFixed(5)}, ${lng.toFixed(5)}`,
        lat,
        lng,
      });
      return;
    }
    const latlng = new window.naver.maps.LatLng(lat, lng);
    const coordFallback: Place = {
      name: "지도에서 선택한 위치",
      address: `${lat.toFixed(5)}, ${lng.toFixed(5)}`,
      lat,
      lng,
    };
    const finish = (response: unknown) => {
      const place = placeFromReverseGeocode(lat, lng, response ?? {});
      const stillCoord =
        place.address === coordFallback.address ||
        /^-?\d+\.?\d*\s*,\s*-?\d+\.?\d*$/.test(place.address.trim());
      resolve(stillCoord ? coordFallback : place);
    };
    // 공식 문서: reverseGeocode는 location + response.result.items[].address
    window.naver.maps.Service.reverseGeocode({ location: latlng }, (status, response) => {
      if (status === window.naver.maps.Service.Status.OK) {
        finish(response);
        return;
      }
      window.naver.maps.Service.reverseGeocode({ coords: latlng }, (_s2, r2) => {
        finish(r2 ?? response);
      });
    });
  });
}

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
  const [originQuery, setOriginQuery] = useState("");
  const [destQuery, setDestQuery] = useState("");
  const [origin, setOrigin] = useState<Place | null>(null);
  const [destination, setDestination] = useState<Place | null>(null);
  const [originResults, setOriginResults] = useState<Place[]>([]);
  const [destResults, setDestResults] = useState<Place[]>([]);

  const [mapPickMode, setMapPickMode] = useState<"none" | "origin" | "destination">("none");
  const [geocodeBusy, setGeocodeBusy] = useState(false);
  const [naverMapJsReady, setNaverMapJsReady] = useState(false);
  const [naverMapLoadError, setNaverMapLoadError] = useState<string | null>(null);

  // 가중치
  const [weights, setWeights] = useState<Record<string, number>>({
    // 기본 1: 균형 경로에서 계단·오르막 회피가 체감되도록 (0이면 백엔드 기본 난이도만 적용)
    stair_avoidance: preferences?.stair_avoidance ?? 1,
    slope_avoidance: preferences?.slope_avoidance ?? 1,
    safety_priority: preferences?.safety_priority ?? 0,
    main_road_prefer: preferences?.main_road_prefer ?? 0,
  });

  // base_weights: 최단/균형/안심(기존 3종) 계산에만 사용
  // custom_weights(슬라이더 값)는 “커스텀 경로” 계산에만 사용하도록 분리한다.
  const baseWeights = useMemo(() => {
    return {
      stair_avoidance: preferences?.stair_avoidance ?? 1,
      slope_avoidance: preferences?.slope_avoidance ?? 1,
      safety_priority: preferences?.safety_priority ?? 0,
      main_road_prefer: preferences?.main_road_prefer ?? 0,
    };
  }, [preferences]);

  // 프로필에서 preferences를 바꾸면 슬라이더(커스텀)의 기본값도 맞춰준다.
  useEffect(() => {
    setWeights({
      stair_avoidance: preferences?.stair_avoidance ?? 1,
      slope_avoidance: preferences?.slope_avoidance ?? 1,
      safety_priority: preferences?.safety_priority ?? 0,
      main_road_prefer: preferences?.main_road_prefer ?? 0,
    });
  }, [preferences]);

  // 경로 결과
  const [routes, setRoutes] = useState<RouteResult[]>([]);
  const [selectedRoute, setSelectedRoute] = useState<RouteResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  // 지도 ref
  const mapRef = useRef<HTMLDivElement>(null);
  const naverMapRef = useRef<naver.maps.Map | null>(null);
  const polylinesRef = useRef<naver.maps.Polyline[]>([]);
  const startMarkerRef = useRef<naver.maps.Marker | null>(null);
  const endMarkerRef = useRef<naver.maps.Marker | null>(null);

  // ── 네이버 지도 SDK 동적 로드 + 초기화 ─────────────────────────
  useEffect(() => {
    if (naverMapRef.current) return;
    let cancelled = false;
    let poll: number | null = null;

    const initMap = (): boolean => {
      if (cancelled || !mapRef.current || naverMapRef.current) return false;
      if (typeof window.naver === "undefined") return false;
      naverMapRef.current = new window.naver.maps.Map(mapRef.current, {
        center: new window.naver.maps.LatLng(37.5665, 126.978),
        zoom: 14,
        mapTypeControl: false,
        scaleControl: false,
      });
      setNaverMapJsReady(true);
      return true;
    };

    setNaverMapLoadError(null);
    void loadNaverMapScript()
      .then(() => {
        if (cancelled) return;
        if (initMap()) return;
        poll = window.setInterval(() => {
          if (cancelled || initMap()) {
            if (poll !== null) {
              window.clearInterval(poll);
              poll = null;
            }
          }
        }, 100);
      })
      .catch((e: unknown) => {
        if (cancelled) return;
        setNaverMapLoadError(e instanceof Error ? e.message : "지도를 불러오지 못했습니다");
      });

    return () => {
      cancelled = true;
      if (poll !== null) window.clearInterval(poll);
    };
  }, []);

  // 지도에서 출발/도착 찍기
  useEffect(() => {
    const map = naverMapRef.current;
    if (!map || typeof window.naver === "undefined" || mapPickMode === "none") return;

    const listener = window.naver.maps.Event.addListener(
      map,
      "click",
      (e: { coord: { lat(): number; lng(): number } }) => {
        const lat = e.coord.lat();
        const lng = e.coord.lng();
        const mode = mapPickMode;
        setMapPickMode("none");
        setGeocodeBusy(true);
        void (async () => {
          try {
            const place = await reverseGeocodeToPlace(lat, lng);
            if (mode === "origin") {
              setOrigin(place);
              setOriginQuery(place.address);
              setOriginResults([]);
            } else {
              setDestination(place);
              setDestQuery(place.address);
              setDestResults([]);
            }
            setRoutes([]);
            setSelectedRoute(null);
            setError("");
            map.setCenter(new window.naver.maps.LatLng(lat, lng));
          } finally {
            setGeocodeBusy(false);
          }
        })();
      },
    );

    return () => {
      window.naver.maps.Event.removeListener(listener);
    };
  }, [mapPickMode]);

  // 컨테이너 크기 변경(모바일 세로 레이아웃 등) 후 타일이 비지 않도록
  useEffect(() => {
    const onResize = () => {
      const map = naverMapRef.current;
      if (!map || typeof window.naver === "undefined") return;
      const E = window.naver.maps.Event as unknown as {
        trigger?: (target: object, eventName: string) => void;
      };
      E.trigger?.(map as unknown as object, "resize");
    };

    let ro: ResizeObserver | null = null;
    const tid = window.setTimeout(() => {
      const el = mapRef.current;
      if (el && typeof ResizeObserver !== "undefined") {
        ro = new ResizeObserver(onResize);
        ro.observe(el);
      }
      onResize();
    }, 0);

    window.addEventListener("resize", onResize);
    return () => {
      window.clearTimeout(tid);
      window.removeEventListener("resize", onResize);
      ro?.disconnect();
    };
  }, []);

  // ── 경로 Polyline 렌더링 ──────────────────────────────────────
  useEffect(() => {
    if (!naverMapRef.current) return;

    // 기존 폴리라인 제거
    polylinesRef.current.forEach((p) => p.setMap(null));
    polylinesRef.current = [];

    const selectedType = selectedRoute?.type;
    // 선택된 경로를 마지막에 그려서(=z-order 최상) 항상 가장 앞으로 오게 한다.
    const orderedRoutes = [...routes].sort((a, b) => {
      const aSel = a.type === selectedType ? 1 : 0;
      const bSel = b.type === selectedType ? 1 : 0;
      return aSel - bSel;
    });

    const SMOOTH_PER_EDGE = 3;
    const MAX_POLY_POINTS = 4500;

    orderedRoutes.forEach((route) => {
      let rawCoords = route.coordinates;
      // 보간 후 점 개수 ≈ (원본 꼭짓점 수) × SMOOTH_PER_EDGE — 긴 경로는 먼저 샘플링해 전 구간이 들어가게 한다.
      const maxRawVerts = Math.max(2, Math.floor(MAX_POLY_POINTS / SMOOTH_PER_EDGE) - 2);
      if (rawCoords.length > maxRawVerts) {
        rawCoords = decimateCoords(rawCoords, maxRawVerts);
      }
      const coords = smoothRoute(rawCoords, SMOOTH_PER_EDGE, MAX_POLY_POINTS);
      const path = coords.map(([lat, lng]) => new window.naver.maps.LatLng(lat, lng));

      const isSelected = selectedRoute?.type === route.type;
      // 배경 지도 위에서도 잘 보이게 바깥(테두리) + 안쪽(메인색) 2겹으로 그린다.
      // 테두리를 흰색으로 두면 바탕(도로/건물)과 겹쳐서 사라질 수 있어서,
      // 지도 위에서도 대비가 좋은 짙은 남색 계열로 설정한다.
      const outlineColor = "#0b1225";
      // 테두리는 “눈에 띄게”만, 본선 색은 선명하게 보이도록 상대 비율을 조정한다.
      const innerWeight = isSelected ? 6 : 4;
      const outerWeight = isSelected ? 8 : 6;
      const innerOpacity = isSelected ? 1 : 0.95;
      const outerOpacity = isSelected ? 0.75 : 0.6;

      const outerPolyline = new window.naver.maps.Polyline({
        map: naverMapRef.current!,
        path,
        strokeColor: outlineColor,
        strokeWeight: outerWeight,
        strokeOpacity: outerOpacity,
        strokeStyle: "solid",
      });

      const innerPolyline = new window.naver.maps.Polyline({
        map: naverMapRef.current!,
        path,
        strokeColor: route.color,
        strokeWeight: innerWeight,
        strokeOpacity: innerOpacity,
        strokeStyle: "solid",
      });

      polylinesRef.current.push(outerPolyline, innerPolyline);
    });

    // 선택된 경로(및 출발/도착지)가 한 눈에 보이도록 bounds에 맞춰 가운데 배치
    const map = naverMapRef.current;
    const coordsForBounds = selectedRoute?.coordinates?.length
      ? selectedRoute.coordinates
      : routes[0]?.coordinates;
    if (map && coordsForBounds && coordsForBounds.length) {
      const bounds = new window.naver.maps.LatLngBounds(
        new window.naver.maps.LatLng(coordsForBounds[0]![0], coordsForBounds[0]![1]),
        new window.naver.maps.LatLng(coordsForBounds[0]![0], coordsForBounds[0]![1]),
      );

      for (const [lat, lng] of coordsForBounds) {
        bounds.extend(new window.naver.maps.LatLng(lat, lng));
      }
      if (origin) bounds.extend(new window.naver.maps.LatLng(origin.lat, origin.lng));
      if (destination)
        bounds.extend(new window.naver.maps.LatLng(destination.lat, destination.lng));

      // Naver Maps는 버전에 따라 fitBounds의 padding 시그니처가 다를 수 있어
      // 가장 안전한 순서로 시도하고, 실패하면 panToBounds로 폴백한다.
      try {
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        (map as any).fitBounds(bounds, { top: 64, right: 64, bottom: 64, left: 64 });
      } catch {
        try {
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          (map as any).fitBounds(bounds);
        } catch {
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          (map as any).panToBounds(bounds);
        }
      }
    }
  }, [routes, selectedRoute, origin, destination]);

  // ── 출발/목적지 라벨 마커 ─────────────────────────────────────
  useEffect(() => {
    const map = naverMapRef.current;
    if (!map || typeof window.naver === "undefined") return;

    // 기존 마커 정리
    if (startMarkerRef.current) {
      startMarkerRef.current.setMap(null);
      startMarkerRef.current = null;
    }
    if (endMarkerRef.current) {
      endMarkerRef.current.setMap(null);
      endMarkerRef.current = null;
    }

    const escapeHtml = (s: string) =>
      s
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#039;");

    const labelText = (p: Place | null, fallback: string) => {
      if (!p) return fallback;
      const name = p.name?.trim() ?? "";
      if (!name) return fallback;
      // 줄바꿈·연속 공백을 한 줄로 (마커 HTML에서 세로로 쌓이는 현상 방지)
      const collapsed = name.replace(/\s+/g, " ").trim();
      if (!collapsed) return fallback;
      // 너무 길면 잘라서 표시
      return collapsed.length > 18 ? `${collapsed.slice(0, 18)}…` : collapsed;
    };

    if (origin) {
      const text = escapeHtml(labelText(origin, "출발지"));
      startMarkerRef.current = new window.naver.maps.Marker({
        map,
        position: new window.naver.maps.LatLng(origin.lat, origin.lng),
        icon: {
          content: `
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:nowrap;
                        padding:2px 8px;border-radius:999px;
                        background:rgba(10,15,30,0.75);
                        border:1px solid rgba(255,255,255,0.16);
                        box-shadow:0 6px 18px rgba(0,0,0,0.22);
                        color:#ffffff;font-size:11px;letter-spacing:-0.02em;
                        white-space:nowrap;max-width:min(280px,92vw);
                        overflow:hidden;text-overflow:ellipsis;">
              <span style="flex-shrink:0;width:8px;height:8px;border-radius:50%;
                           background:#4ade80;box-shadow:0 0 0 3px rgba(74,222,128,0.22);"></span>
              <span style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis;min-width:0;
                           word-break:keep-all;">${text}</span>
            </div>
          `,
          anchor: new window.naver.maps.Point(20, 10),
        },
      });
    }

    if (destination) {
      const text = escapeHtml(labelText(destination, "목적지"));
      endMarkerRef.current = new window.naver.maps.Marker({
        map,
        position: new window.naver.maps.LatLng(destination.lat, destination.lng),
        icon: {
          content: `
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:nowrap;
                        padding:2px 8px;border-radius:999px;
                        background:rgba(10,15,30,0.75);
                        border:1px solid rgba(255,255,255,0.16);
                        box-shadow:0 6px 18px rgba(0,0,0,0.22);
                        color:#ffffff;font-size:11px;letter-spacing:-0.02em;
                        white-space:nowrap;max-width:min(280px,92vw);
                        overflow:hidden;text-overflow:ellipsis;">
              <span style="flex-shrink:0;width:8px;height:8px;border-radius:50%;
                           background:#fbbf24;box-shadow:0 0 0 3px rgba(251,191,36,0.22);"></span>
              <span style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis;min-width:0;
                           word-break:keep-all;">${text}</span>
            </div>
          `,
          anchor: new window.naver.maps.Point(20, 10),
        },
      });
    }
  }, [origin, destination]);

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
        const toLatLng = (x: number, y: number): Promise<{ lat: number; lng: number }> => {
          if (x > 1000 && y > 1000) {
            return Promise.resolve({ lat: y / 1e7, lng: x / 1e7 });
          }
          return (async () => {
            if (typeof window.naver === "undefined") {
              await loadNaverMapScript();
            }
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
            return new Promise<{ lat: number; lng: number }>((resolve, reject) => {
              try {
                maps.TransCoord.fromTM128ToLatLng(tm, (latlng) => {
                  resolve({ lat: latlng.lat(), lng: latlng.lng() });
                });
              } catch (e) {
                reject(e);
              }
            });
          })();
        };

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
          }),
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
          baseWeights,
          weights,
        );

        if (seq !== routeReqSeq.current) return;

        const raw = data as unknown as {
          shortest: {
            path: { lat: number; lng: number }[];
            total_distance_meters: number;
            detour_index: number;
          };
          balanced: {
            path: { lat: number; lng: number }[];
            total_distance_meters: number;
            detour_index: number;
          };
          safe: {
            path: { lat: number; lng: number }[];
            total_distance_meters: number;
            detour_index: number;
          };
          custom: {
            path: { lat: number; lng: number }[];
            total_distance_meters: number;
            detour_index: number;
          };
        };

        const enriched: RouteResult[] = [
          {
            ...ROUTE_TYPES[0],
            coordinates: raw.shortest.path.map((p) => [p.lat, p.lng] as [number, number]),
            distance_meters: raw.shortest.total_distance_meters,
            detour_index: raw.shortest.detour_index,
            estimated_minutes: Math.ceil(raw.shortest.total_distance_meters / 67),
          },
          {
            ...ROUTE_TYPES[1],
            coordinates: raw.balanced.path.map((p) => [p.lat, p.lng] as [number, number]),
            distance_meters: raw.balanced.total_distance_meters,
            detour_index: raw.balanced.detour_index,
            estimated_minutes: Math.ceil(raw.balanced.total_distance_meters / 67),
          },
          {
            ...ROUTE_TYPES[2],
            coordinates: raw.safe.path.map((p) => [p.lat, p.lng] as [number, number]),
            distance_meters: raw.safe.total_distance_meters,
            detour_index: raw.safe.detour_index,
            estimated_minutes: Math.ceil(raw.safe.total_distance_meters / 67),
          },
          {
            ...ROUTE_TYPES[3],
            coordinates: raw.custom.path.map((p) => [p.lat, p.lng] as [number, number]),
            distance_meters: raw.custom.total_distance_meters,
            detour_index: raw.custom.detour_index,
            estimated_minutes: Math.ceil(raw.custom.total_distance_meters / 67),
          },
        ];
        setRoutes(enriched);
        const balanced = enriched.find((r) => r.type === "balanced");
        setSelectedRoute(balanced ?? enriched[0]!);
        lastFetchedWeightsRef.current = JSON.stringify(weights);
      } catch (err: unknown) {
        if (seq !== routeReqSeq.current) return;
        setError(
          (err as { response?: { data?: { error?: string } } })?.response?.data?.error ??
            "경로를 찾지 못했습니다",
        );
      } finally {
        if (seq === routeReqSeq.current) setLoading(false);
      }
    },
    [origin, destination, weights, baseWeights],
  );

  const handleFindRoute = useCallback(() => {
    if (!origin || !destination) {
      setError("출발지와 도착지를 모두 선택해주세요");
      return;
    }
    void runRouteRequest({ resetVisual: true });
  }, [origin, destination, runRouteRequest]);

  // 이미 경로를 한 번 받은 뒤 슬라이더만 바꾼 경우 자동 재요청
  // (커스텀 경로가 슬라이더 가중치를 쓰도록)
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
    <div
      className="
        flex w-full min-h-0 flex-1 flex-col md:flex-row bg-[hsl(var(--background))]
        max-md:min-h-[calc(100dvh-8.5rem)]
        md:h-[calc(100dvh-3.5rem)] md:max-h-[calc(100dvh-3.5rem)]
      "
    >
      {/* ── 좌측 패널 ── */}
      <aside className="w-full md:w-80 flex-shrink-0 flex flex-col border-r border-slate-200/90 dark:border-white/10 overflow-y-auto max-md:max-h-[42vh]">
        <div className="p-6 border-b border-slate-200/70 dark:border-white/5">
          <h2 className="text-slate-500 dark:text-white/60 text-xs tracking-[0.3em] mb-4">경로 찾기</h2>

          {/* 출발지 검색 */}
          <SearchField
            label="출발지"
            query={originQuery}
            selected={origin}
            results={originResults}
            onChange={(q) => {
              setMapPickMode("none");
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
                setMapPickMode("none");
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

          <div className="mt-4 flex flex-wrap gap-2">
            <Button
              type="button"
              size="sm"
              variant={mapPickMode === "origin" ? "default" : "outline"}
              disabled={!naverMapJsReady || geocodeBusy}
              className={
                mapPickMode === "origin"
                  ? "text-xs"
                  : "text-xs border-slate-300 bg-transparent text-slate-600 hover:bg-slate-100 dark:border-white/15 dark:text-white/65 dark:hover:bg-white/[0.06]"
              }
              onClick={() => setMapPickMode((m) => (m === "origin" ? "none" : "origin"))}
            >
              출발지 · 지도에서 찍기
            </Button>
            <Button
              type="button"
              size="sm"
              variant={mapPickMode === "destination" ? "default" : "outline"}
              disabled={!naverMapJsReady || geocodeBusy}
              className={
                mapPickMode === "destination"
                  ? "text-xs"
                  : "text-xs border-slate-300 bg-transparent text-slate-600 hover:bg-slate-100 dark:border-white/15 dark:text-white/65 dark:hover:bg-white/[0.06]"
              }
              onClick={() => setMapPickMode((m) => (m === "destination" ? "none" : "destination"))}
            >
              도착지 · 지도에서 찍기
            </Button>
          </div>
          <p className="text-slate-500 dark:text-white/25 text-[10px] mt-2 leading-relaxed">
            버튼을 켠 뒤 지도를 탭하면 해당 위치의 주소가 출발/도착란에 들어갑니다. 다시 누르면 선택
            모드가 꺼집니다.
          </p>
        </div>

        {/* 가중치 슬라이더 */}
        <div className="p-6 border-b border-slate-200/70 dark:border-white/5">
          <p className="text-slate-600 dark:text-white/30 text-xs tracking-widest mb-1">회피 / 선호 강도</p>
          <p className="text-slate-500 dark:text-white/20 text-[10px] mb-3 leading-relaxed">
            경로를 이미 찾은 뒤에는 슬라이더를 바꾸면 잠시 후 자동으로 다시 계산됩니다. 이때
            슬라이더 값은 “커스텀 경로”에만 반영되며, 최단/균형/안심은 기본 로직을 유지합니다.
            구간에 계단/경사 데이터가 거의 없으면 선이 비슷해 보일 수 있습니다.
          </p>
          <div className="flex flex-col gap-4">
            {WEIGHT_CONFIGS.map(({ key, label, desc, icon }) => (
              <div key={key}>
                <div className="flex items-center justify-between mb-2">
                  <div className="flex items-center gap-2">
                    <span className="text-slate-400 dark:text-white/40 text-xs">{icon}</span>
                    <span className="text-slate-700 dark:text-white/70 text-xs">{label}</span>
                  </div>
                  <span className={`text-xs font-bold ${LEVEL_COLORS[weights[key] ?? 0]}`}>
                    {LEVEL_LABELS[weights[key] ?? 0]}
                  </span>
                </div>
                <Slider
                  min={0}
                  max={3}
                  step={1}
                  value={[weights[key] ?? 0]}
                  onValueChange={(v) => setWeights((prev) => ({ ...prev, [key]: v[0] ?? 0 }))}
                />
                <p className="text-slate-500 dark:text-white/20 text-[10px] mt-1">{desc}</p>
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
            <p className="text-slate-600 dark:text-white/30 text-xs tracking-widest mb-2">경로 결과</p>
            <p className="text-slate-500 dark:text-white/25 text-[10px] -mt-2">
              걸음 수는 거리 기반 추정(보폭 {DEFAULT_STRIDE_METERS}m 가정)
            </p>
            {routes.map((route) => (
              <button
                key={route.type}
                onClick={() => setSelectedRoute(route)}
                className={`w-full text-left ${
                  selectedRoute?.type === route.type
                    ? "ring-1 ring-slate-300 dark:ring-white/20"
                    : "hover:ring-1 hover:ring-slate-200 dark:hover:ring-white/10"
                }`}
              >
                <Card className="p-4">
                  <div className="flex items-center justify-between mb-1">
                    <span className="text-xs font-bold" style={{ color: route.color }}>
                      {route.label}
                    </span>
                    <span className="text-slate-500 dark:text-white/40 text-xs">{route.estimated_minutes}분</span>
                  </div>
                  <div className="flex items-center gap-3 text-[10px] text-slate-500 dark:text-white/30">
                    <span>{(route.distance_meters / 1000).toFixed(2)} km</span>
                    <span>우회율 ×{route.detour_index?.toFixed(2) ?? "-"}</span>
                    <span className="tabular-nums">
                      걸음 수 ≈ {estimateSteps(route.distance_meters).toLocaleString()}걸음
                    </span>
                  </div>
                </Card>
              </button>
            ))}
          </div>
        )}
      </aside>

      {/* ── 지도 영역 (모바일: 최소 높이 보장 + absolute로 타일이 꽉 차게) ── */}
      <div className="relative w-full flex-1 min-h-0 max-md:min-h-[min(46dvh,420px)]">
        <div
          ref={mapRef}
          className={`absolute inset-0 h-full w-full md:relative md:h-full ${
            mapPickMode !== "none" ? "cursor-crosshair" : ""
          }`}
        />

        {mapPickMode !== "none" && naverMapJsReady && (
          <div className="pointer-events-none absolute left-1/2 top-3 z-[500] max-w-[min(92%,360px)] -translate-x-1/2 rounded-full border border-[#4ade80]/35 bg-white/95 text-[#15803d] dark:bg-[#0a0f1e]/92 dark:text-[#4ade80] px-4 py-2 text-center text-[11px] shadow-lg backdrop-blur-sm">
            {mapPickMode === "origin" ? "출발지" : "도착지"}를 지도에서 탭하세요
          </div>
        )}

        {geocodeBusy && (
          <div className="absolute inset-0 z-[400] flex items-center justify-center bg-black/25 backdrop-blur-[1px]">
            <span className="rounded-lg border border-slate-200 bg-white/95 text-slate-700 dark:border-white/10 dark:bg-[#0a0f1e]/90 dark:text-white/80 px-4 py-2 text-xs">
              주소를 불러오는 중…
            </span>
          </div>
        )}

        {/* 지도 SDK 로드 전·실패 안내 */}
        {!naverMapJsReady && !naverMapLoadError && (
          <div className="absolute inset-0 flex items-center justify-center bg-slate-100/95 dark:bg-[#0a0f1e]/90">
            <div className="text-center">
              <div className="text-[#16a34a]/40 dark:text-[#4ade80]/30 text-4xl mb-4">◈</div>
              <p className="text-slate-600 dark:text-white/30 text-xs tracking-widest">네이버 지도를 불러오는 중...</p>
              <p className="text-slate-500 dark:text-white/20 text-[10px] mt-2">
                VITE_NAVER_MAP_CLIENT_ID 환경변수를 설정해주세요
              </p>
            </div>
          </div>
        )}
        {naverMapLoadError && (
          <div className="absolute inset-0 flex items-center justify-center bg-slate-100/95 dark:bg-[#0a0f1e]/90">
            <div className="text-center px-4 max-w-sm">
              <p className="text-red-600 dark:text-red-400 text-xs">{naverMapLoadError}</p>
              <p className="text-slate-500 dark:text-white/25 text-[10px] mt-2">
                .env 의 VITE_NAVER_MAP_CLIENT_ID 를 확인한 뒤 프론트를 다시 빌드하세요.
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
  label,
  query,
  selected,
  results,
  onChange,
  onSelect,
  placeholder,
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
      <Label className="block text-slate-500 dark:text-white/30 text-[10px] tracking-widest mb-1.5">{label}</Label>
      <div className="relative">
        <span className="text-slate-400 dark:text-white/30 text-xs">{selected ? "◉" : "○"}</span>
        <Input
          type="text"
          value={query}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          className={
            selected
              ? "border-[#4ade80]/40 bg-white dark:bg-transparent"
              : "border-slate-200 bg-white dark:border-white/10 dark:bg-transparent"
          }
        />
      </div>

      {selected?.address?.trim() && selected.address.trim() !== query.trim() && (
        <p className="mt-1.5 text-[10px] leading-snug text-slate-500 dark:text-white/45 pl-1 border-l-2 border-[#4ade80]/25 pl-2">
          {selected.address}
        </p>
      )}

      {/* 검색 결과 드롭다운 */}
      {results.length > 0 && (
        <div className="absolute top-full left-0 right-0 z-50 mt-1 bg-white border border-slate-200 rounded-lg overflow-hidden shadow-xl dark:bg-[#111827] dark:border-white/10">
          {results.slice(0, 5).map((place, index) => (
            <button
              key={`${place.lat}-${place.lng}-${index}`}
              onMouseDown={(e) => {
                e.preventDefault(); // onBlur 발생 전에 선택 처리
                onSelect(place);
              }}
              className="w-full text-left px-4 py-3 text-xs text-slate-600 hover:bg-slate-50 hover:text-slate-900 transition-all border-b border-slate-100 last:border-0 dark:text-white/60 dark:hover:bg-white/5 dark:hover:text-white dark:border-white/5"
            >
              <div className="flex flex-col gap-0.5">
                <span>
                  <span className="text-[#4ade80]/60 mr-2">◎</span>
                  {place.name}
                </span>
                {place.address && (
                  <span className="text-slate-400 dark:text-white/25 text-[10px] pl-5">{place.address}</span>
                )}
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
