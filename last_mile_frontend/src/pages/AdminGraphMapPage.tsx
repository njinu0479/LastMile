// Admin — 반영된 노드/엣지(그래프) 미리보기
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { spatialAPI } from "../api/client";
import {
  RegionQueryControls,
  type RegionQueryControlsHandle,
} from "../components/admin/RegionQueryControls";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import type { BBoxStrings } from "../lib/adminMapRegion";

type GraphContextPayload = Awaited<ReturnType<typeof spatialAPI.getGraphContext>>["data"];

type NodeType = "street" | "park_entry" | "park_exit" | "gateway" | string;

const NODE_COLORS: Record<string, string> = {
  street: "#64748b",
  park_entry: "#22c55e",
  park_exit: "#16a34a",
  gateway: "#ef4444",
};

const ADDED_NODE_COLOR = "#3b82f6"; // 파란색: 승인/관리자 생성 노드(gw_*, admin_*)

const DEFAULT_BBOX: BBoxStrings = {
  minLat: "37.48",
  minLng: "126.92",
  maxLat: "37.58",
  maxLng: "127.14",
};

export default function AdminGraphMapPage() {
  const mapDivRef = useRef<HTMLDivElement>(null);
  const mapRef = useRef<L.Map | null>(null);
  const regionQueryRef = useRef<RegionQueryControlsHandle | null>(null);
  const [mapReady, setMapReady] = useState(false);
  const [pickCenterOnMap, setPickCenterOnMap] = useState(false);
  const nodeLayerRef = useRef<L.LayerGroup | null>(null);
  const edgeLayerRef = useRef<L.LayerGroup | null>(null);
  const overlayLayerRef = useRef<L.LayerGroup | null>(null);

  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(false); // 서버 fetch 로딩
  const [drawing, setDrawing] = useState(false); // Leaflet 렌더링 청크 로딩
  const [data, setData] = useState<GraphContextPayload | null>(null);

  // 기본 BBox는 “가능한 한 크게” 잡되, backend의 validateBBox(maxSpanDeg=2.0) 제약을 넘지 않도록 설정한다.
  // (사용자가 input으로 더 조절할 수도 있음)
  // 너무 큰 BBox는 응답이 수십만 노드/엣지로 폭증해 백엔드/브라우저 모두 렉/재시작 위험이 크다.
  // 기본은 “작은” 서울 일부로 설정한다. (필요시 사용자가 확대)
  const [bbox, setBbox] = useState<BBoxStrings>(() => ({ ...DEFAULT_BBOX }));

  // 렌더링 캡(백엔드 응답 자체를 줄이진 못하지만, Leaflet 렌더링 비용은 제어)
  // 0 또는 음수면 “전체 표시”
  const [nodeCap, setNodeCap] = useState(0);
  const [edgeCap, setEdgeCap] = useState(0);

  const [showNodes, setShowNodes] = useState(true);
  const [showEdges, setShowEdges] = useState(true);

  const [editMode, setEditMode] = useState(false);
  const [editInfo, setEditInfo] = useState<string>("");
  const [selectedNodes, setSelectedNodes] = useState<string[]>([]);
  const [pendingMapClick, setPendingMapClick] = useState<"none" | "add_node">("none");

  const [appliedCaps, setAppliedCaps] = useState<{ nodes: number; edges: number } | null>(null);
  const [drawProgress, setDrawProgress] = useState<{
    nodesDone: number;
    edgesDone: number;
    nodesTotal: number;
    edgesTotal: number;
  } | null>(null);

  const fetchGraph = useCallback(async (box: BBoxStrings) => {
    setLoading(true);
    setDrawing(false);
    setDrawProgress(null);
    setErr("");
    setAppliedCaps(null);
    try {
      const res = await spatialAPI.getGraphContext({
        min_lat: parseFloat(box.minLat),
        min_lng: parseFloat(box.minLng),
        max_lat: parseFloat(box.maxLat),
        max_lng: parseFloat(box.maxLng),
      });
      setData(res.data);
    } catch (e: unknown) {
      const msg =
        (e as { response?: { data?: { error?: string } } })?.response?.data?.error ??
        "그래프 데이터를 불러오지 못했습니다";
      setErr(msg);
      setData(null);
    } finally {
      setLoading(false);
    }
  }, []);

  const bboxSpan = useMemo(() => {
    const a = Math.abs(parseFloat(bbox.maxLat) - parseFloat(bbox.minLat));
    const b = Math.abs(parseFloat(bbox.maxLng) - parseFloat(bbox.minLng));
    return { latSpan: isFinite(a) ? a : 0, lngSpan: isFinite(b) ? b : 0 };
  }, [bbox]);

  // 좁은 범위에서는 “전부 표시”를 기본값처럼 동작시키기 위해 cap을 자동 해제한다.
  // 넓은 범위에서는 cap을 사용자가 직접 설정하도록 유지(기본 0이더라도 응답 자체가 크면 위험)
  useEffect(() => {
    if (bboxSpan.latSpan <= 0.12 && bboxSpan.lngSpan <= 0.22) {
      // 좁은 BBox: 전부 표시
      setNodeCap(0);
      setEdgeCap(0);
    }
  }, [bboxSpan.latSpan, bboxSpan.lngSpan]);

  const nodeById = useMemo(() => {
    if (!data) return new Map<string, { lat: number; lng: number; type: NodeType }>();
    const m = new Map<string, { lat: number; lng: number; type: NodeType }>();
    for (const n of data.nodes) m.set(n.id, { lat: n.lat, lng: n.lng, type: n.type });
    return m;
  }, [data]);

  /** 현재 조회된 그래프 데이터 기준, 선택된 두 노드 사이 엣지(양방향) */
  const edgesBetweenSelection = useMemo(() => {
    if (!data || selectedNodes.length !== 2) return [];
    const [a, b] = selectedNodes;
    return data.edges.filter(
      (e) => (e.from_id === a && e.to_id === b) || (e.from_id === b && e.to_id === a),
    );
  }, [data, selectedNodes]);

  // 대량 노드에서도 “선택”이 되도록, 마커 클릭 대신 “지도 클릭 → 최근접 노드 선택”을 사용한다.
  // 간단한 그리드 인덱스(버킷)로 최근접 후보를 줄인다.
  const nodeGridIndex = useMemo(() => {
    if (!data) return null;
    // cell 크기(도 단위). 대략 0.0003° ≈ 33m(위도 기준)
    const cell = 0.0003;
    const grid = new Map<string, string[]>();
    const keyOf = (lat: number, lng: number) =>
      `${Math.floor(lat / cell)}:${Math.floor(lng / cell)}`;
    for (const n of data.nodes) {
      const k = keyOf(n.lat, n.lng);
      const arr = grid.get(k);
      if (arr) arr.push(n.id);
      else grid.set(k, [n.id]);
    }
    return { cell, grid };
  }, [data]);

  const findNearestNodeId = useCallback(
    (lat: number, lng: number) => {
      if (!nodeGridIndex || !data) return null;
      const { cell, grid } = nodeGridIndex;
      const cx = Math.floor(lat / cell);
      const cy = Math.floor(lng / cell);

      // 주변 3x3 셀 후보
      const candidates: string[] = [];
      for (let dx = -1; dx <= 1; dx++) {
        for (let dy = -1; dy <= 1; dy++) {
          const arr = grid.get(`${cx + dx}:${cy + dy}`);
          if (arr) candidates.push(...arr);
        }
      }
      if (candidates.length === 0) return null;

      // 가까운 노드 찾기 (도 단위 제곱거리)
      let bestId: string | null = null;
      let bestD2 = Infinity;
      for (const id of candidates) {
        const n = nodeById.get(id);
        if (!n) continue;
        const dLat = n.lat - lat;
        const dLng = n.lng - lng;
        const d2 = dLat * dLat + dLng * dLng;
        if (d2 < bestD2) {
          bestD2 = d2;
          bestId = id;
        }
      }

      // 너무 멀면 선택하지 않음 (대략 60m 정도)
      // 0.00055° ~ 61m(위도 기준)
      const maxDeg = 0.00055;
      if (bestId && bestD2 > maxDeg * maxDeg) return null;
      return bestId;
    },
    [data, nodeById, nodeGridIndex],
  );

  // Leaflet map은 한 번만 만들고, 데이터가 바뀔 때는 레이어만 교체한다.
  useEffect(() => {
    if (!mapDivRef.current) return;
    if (mapRef.current) return;

    const map = L.map(mapDivRef.current, {
      scrollWheelZoom: true,
      preferCanvas: true,
    });

    L.tileLayer("https://{s}.basemaps.cartocdn.com/light_all/{z}/{x}/{y}.png", {
      maxZoom: 20,
      attribution:
        '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> &copy; <a href="https://carto.com/attributions">CARTO</a>',
      subdomains: "abcd",
    }).addTo(map);

    nodeLayerRef.current = L.layerGroup().addTo(map);
    edgeLayerRef.current = L.layerGroup().addTo(map);
    overlayLayerRef.current = L.layerGroup().addTo(map);
    mapRef.current = map;
    setMapReady(true);

    const onResize = () => {
      map.invalidateSize();
    };
    window.addEventListener("resize", onResize);
    queueMicrotask(onResize);

    return () => {
      window.removeEventListener("resize", onResize);
      setMapReady(false);
      map.remove();
      mapRef.current = null;
      nodeLayerRef.current = null;
      edgeLayerRef.current = null;
      overlayLayerRef.current = null;
    };
  }, []);

  // 지도에서 중심 찍기 / 편집 모드 노드 선택 (노드 추가 1회 클릭은 별도 핸들러)
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    if (pendingMapClick !== "none") return;

    const onClick = (ev: L.LeafletMouseEvent) => {
      if (pickCenterOnMap) {
        regionQueryRef.current?.applyCenterFromMap(ev.latlng.lat, ev.latlng.lng);
        setPickCenterOnMap(false);
        return;
      }
      if (!editMode) return;
      const id = findNearestNodeId(ev.latlng.lat, ev.latlng.lng);
      if (!id) return;
      setSelectedNodes((prev) => {
        if (prev.includes(id)) return prev.filter((x) => x !== id);
        const next = [...prev, id];
        return next.slice(-2);
      });
    };
    map.on("click", onClick);
    return () => {
      map.off("click", onClick);
    };
  }, [editMode, pendingMapClick, findNearestNodeId, pickCenterOnMap]);

  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    const el = map.getContainer();
    if (!pickCenterOnMap) return;
    const prev = el.style.cursor;
    el.style.cursor = "crosshair";
    return () => {
      el.style.cursor = prev;
    };
  }, [pickCenterOnMap]);

  useEffect(() => {
    if (!data || !mapRef.current) return;
    setDrawing(true);
    setDrawProgress(null);

    const map = mapRef.current;
    const nodeLayer = nodeLayerRef.current;
    const edgeLayer = edgeLayerRef.current;
    const overlayLayer = overlayLayerRef.current;
    if (!nodeLayer || !edgeLayer || !overlayLayer) return;

    nodeLayer.clearLayers();
    edgeLayer.clearLayers();
    overlayLayer.clearLayers();

    // BBox 기반 fit
    const bounds = L.latLngBounds(
      [data.bbox.min_lat, data.bbox.min_lng],
      [data.bbox.max_lat, data.bbox.max_lng],
    );
    map.fitBounds(bounds, { padding: [24, 24] });

    // SVG(기본) 대신 Canvas 렌더러를 사용하면 대량 Path 렌더링이 훨씬 덜 버벅인다.
    const renderer = L.canvas({ padding: 0.5 });

    const nodesTotal = showNodes ? data.nodes.length : 0;
    const edgesTotal = showEdges ? data.edges.length : 0;
    setDrawProgress({
      nodesDone: 0,
      edgesDone: 0,
      nodesTotal,
      edgesTotal,
    });

    let cancelled = false;

    const drawnNodesCap = nodeCap > 0 ? nodeCap : data.nodes.length;
    const drawnEdgesCap = edgeCap > 0 ? edgeCap : data.edges.length;

    const NODES_CHUNK = 400;
    const EDGES_CHUNK = 900;

    const sleep0 = () => new Promise<void>((r) => setTimeout(r, 0));

    const drawAll = async () => {
      let nodesDrawn = 0;
      let edgesDrawn = 0;

      if (showNodes) {
        for (let i = 0; i < Math.min(data.nodes.length, drawnNodesCap); i += NODES_CHUNK) {
          if (cancelled) return;
          const chunk = data.nodes.slice(i, i + NODES_CHUNK);
          for (const n of chunk) {
            const c =
              (typeof n.id === "string" && (n.id.startsWith("gw_") || n.id.startsWith("admin_"))
                ? ADDED_NODE_COLOR
                : NODE_COLORS[n.type]) ?? "#94a3b8";
            L.circleMarker([n.lat, n.lng], {
              radius: 3,
              color: c,
              weight: 1,
              fillColor: c,
              fillOpacity: 0.85,
              renderer,
            }).addTo(nodeLayer);
            nodesDrawn += 1;
          }

          setDrawProgress((p) =>
            p
              ? {
                  ...p,
                  nodesDone: nodesDrawn,
                }
              : p,
          );
          await sleep0();
        }
      }

      if (showEdges) {
        // 엣지는 개별 polyline을 수천 개 만들면 매우 느리다.
        // 동일한 스타일(색)끼리 “멀티폴리라인”으로 묶어서 레이어 개수를 줄인다.
        const segmentsByColor: Record<string, [number, number][][]> = Object.create(null);

        for (let i = 0; i < Math.min(data.edges.length, drawnEdgesCap); i += EDGES_CHUNK) {
          if (cancelled) return;
          const chunk = data.edges.slice(i, i + EDGES_CHUNK);
          for (const e of chunk) {
            const a = nodeById.get(e.from_id);
            const b = nodeById.get(e.to_id);
            if (!a || !b) continue;
            edgesDrawn += 1;

            // 간단한 안전 힌트 색: 계단 있으면 빨강, 경사/조명/CCTV는 연한 색으로
            const hasStair = !!e.features?.HasStair;
            const slope = e.features?.SlopeGrade ?? 0;
            const light = e.features?.LightDensity ?? 0;
            const cctv = e.features?.CCTVDensity ?? 0;

            let color = "#64748b";
            if (hasStair) color = "#ef4444";
            else if (slope >= 0.4) color = "#f59e0b";
            else if (light >= 0.7 && cctv >= 0.7) color = "#22c55e";

            (segmentsByColor[color] ??= []).push([
              [a.lat, a.lng],
              [b.lat, b.lng],
            ]);
          }

          setDrawProgress((p) =>
            p
              ? {
                  ...p,
                  edgesDone: edgesDrawn,
                }
              : p,
          );
          await sleep0();
        }

        // 청크 루프가 끝난 뒤 한 번에 레이어 생성(색상별 1개)
        for (const [color, segments] of Object.entries(segmentsByColor)) {
          if (!segments.length) continue;
          L.polyline(segments as unknown as L.LatLngExpression[][], {
            color,
            weight: 2,
            opacity: 0.55,
            renderer,
          }).addTo(edgeLayer);
        }
      }

      setAppliedCaps({ nodes: nodesDrawn, edges: edgesDrawn });
    };

    void drawAll().finally(() => {
      if (cancelled) return;
      setDrawing(false);
    });

    return () => {
      cancelled = true;
      setDrawing(false);
    };
  }, [data, showNodes, showEdges, nodeCap, edgeCap, nodeById]);

  // 선택 하이라이트는 “전체 재렌더링” 없이 overlay만 갱신한다.
  useEffect(() => {
    const overlayLayer = overlayLayerRef.current;
    if (!overlayLayer) return;

    overlayLayer.clearLayers();
    if (!editMode || selectedNodes.length === 0) return;

    const renderer = L.canvas({ padding: 0.5 });
    for (const id of selectedNodes) {
      const n = nodeById.get(id);
      if (!n) continue;
      L.circleMarker([n.lat, n.lng], {
        radius: 8,
        color: "#ffffff",
        weight: 2,
        fillColor: "#3b82f6",
        fillOpacity: 0.95,
        renderer,
      }).addTo(overlayLayer);
    }
  }, [editMode, selectedNodes, nodeById]);

  useEffect(() => {
    void fetchGraph(DEFAULT_BBOX);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 최초 1회만 기본 BBox로 로드
  }, []);

  return (
    <div className="min-h-screen bg-slate-50 text-slate-800 dark:bg-[#0a0f1e] dark:text-white/90 p-4 md:p-6 flex flex-col gap-4">
      <div>
        <h1 className="text-lg font-semibold tracking-tight text-[#15803d] dark:text-[#4ade80]/90">
          반영된 그래프 미리보기
        </h1>
        <p className="text-slate-600 dark:text-white/40 text-xs mt-1 max-w-2xl leading-relaxed">
          <strong className="text-slate-900 dark:text-white/55">지도에서 중심 찍기</strong>로 클릭 한
          번에 중심 위·경도를 넣거나, 반경으로 조회하세요. 지도를 움직인 뒤{" "}
          <strong className="text-slate-900 dark:text-white/55">지도에 보이는 영역으로 조회</strong>도
          가능합니다. 응답이 커질 수 있으니 반경을 작게 하고, 노드/엣지 렌더링 캡을 사용하세요.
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
        onFetch={(b) => void fetchGraph(b)}
        loading={loading}
        mapRef={mapRef}
        mapReady={mapReady}
        pickCenterOnMap={pickCenterOnMap}
        onPickCenterOnMapChange={setPickCenterOnMap}
        trailing={
          <div className="flex flex-wrap gap-2 items-end">
            <div className="w-36">
              <Label className="text-[10px] text-slate-500 dark:text-white/40">node cap (0=전체)</Label>
              <Input
                value={nodeCap}
                onChange={(e) => setNodeCap(parseInt(e.target.value, 10) || 0)}
                className="h-9 text-xs bg-white border-slate-200 font-mono dark:bg-white/5 dark:border-white/10"
              />
            </div>
            <div className="w-36">
              <Label className="text-[10px] text-slate-500 dark:text-white/40">edge cap (0=전체)</Label>
              <Input
                value={edgeCap}
                onChange={(e) => setEdgeCap(parseInt(e.target.value, 10) || 0)}
                className="h-9 text-xs bg-white border-slate-200 font-mono dark:bg-white/5 dark:border-white/10"
              />
            </div>
          </div>
        }
      />

      <div className="flex flex-wrap gap-4 text-xs text-slate-700 dark:text-white/60">
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showNodes}
            onChange={(e) => setShowNodes(e.target.checked)}
          />
          <span>노드</span>
        </label>
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={showEdges}
            onChange={(e) => setShowEdges(e.target.checked)}
          />
          <span>엣지</span>
        </label>
        <label className="flex items-center gap-2 cursor-pointer">
          <input
            type="checkbox"
            checked={editMode}
            onChange={(e) => {
              setEditMode(e.target.checked);
              setSelectedNodes([]);
              setPendingMapClick("none");
              setPickCenterOnMap(false);
              setEditInfo("");
            }}
          />
          <span>편집</span>
        </label>
      </div>

      {editMode && (
        <div className="flex flex-wrap gap-2 items-center text-xs">
          <Button
            type="button"
            className="h-8"
            onClick={async () => {
              const map = mapRef.current;
              if (!map) return;
              setEditInfo("지도에서 위치를 한 번 클릭하면 노드가 생성됩니다.");
              setPickCenterOnMap(false);
              setPendingMapClick("add_node");
              const handler = async (ev: L.LeafletMouseEvent) => {
                map.off("click", handler);
                setPendingMapClick("none");
                const { lat, lng } = ev.latlng;
                try {
                  await spatialAPI.createGraphNode({ lat, lng, type: "gateway" });
                  setEditInfo("노드 생성 완료. 새로고침 중…");
                  await fetchGraph(bbox);
                } catch (e: unknown) {
                  setEditInfo(
                    (e as { response?: { data?: { error?: string } } })?.response?.data?.error ??
                      "노드 생성 실패",
                  );
                }
              };
              map.on("click", handler);
            }}
          >
            노드 추가
          </Button>

          <Button
            type="button"
            className="h-8"
            disabled={selectedNodes.length !== 2}
            onClick={async () => {
              if (selectedNodes.length !== 2) return;
              try {
                const res = await spatialAPI.createGraphEdge({
                  from_id: selectedNodes[0]!,
                  to_id: selectedNodes[1]!,
                });
                setEditInfo(`엣지 생성 완료: ${res.data.id}`);
                await fetchGraph(bbox);
              } catch (e: unknown) {
                setEditInfo(
                  (e as { response?: { data?: { error?: string } } })?.response?.data?.error ??
                    "엣지 생성 실패",
                );
              }
            }}
          >
            엣지 연결(선택 2개)
          </Button>

          <Button
            type="button"
            className="h-8"
            disabled={selectedNodes.length !== 1}
            onClick={async () => {
              const id = selectedNodes[0];
              if (!id) return;
              try {
                await spatialAPI.deleteGraphNode(id);
                setSelectedNodes([]);
                setEditInfo(`노드 삭제(비활성화) 완료: ${id}`);
                await fetchGraph(bbox);
              } catch (e: unknown) {
                setEditInfo(
                  (e as { response?: { data?: { error?: string } } })?.response?.data?.error ??
                    "노드 삭제 실패",
                );
              }
            }}
          >
            선택 노드 삭제
          </Button>

          <Button
            type="button"
            className="h-8"
            disabled={selectedNodes.length !== 2 || edgesBetweenSelection.length === 0}
            onClick={async () => {
              if (edgesBetweenSelection.length === 0) return;
              try {
                for (const e of edgesBetweenSelection) {
                  await spatialAPI.deleteGraphEdge(e.id);
                }
                setEditInfo(
                  edgesBetweenSelection.length === 1
                    ? `선택 두 노드 사이 엣지 삭제: ${edgesBetweenSelection[0]!.id}`
                    : `선택 두 노드 사이 엣지 ${edgesBetweenSelection.length}개 삭제`,
                );
                await fetchGraph(bbox);
              } catch (e: unknown) {
                setEditInfo(
                  (e as { response?: { data?: { error?: string } } })?.response?.data?.error ??
                    "엣지 삭제 실패",
                );
              }
            }}
          >
            선택 두 노드 사이 엣지 삭제
          </Button>

          <div className="text-slate-600 dark:text-white/40 text-[11px] ml-2 flex flex-wrap items-center gap-x-2 gap-y-1">
            <span>선택된 노드: {selectedNodes.join(" , ") || "-"}</span>
            {selectedNodes.length === 2 && edgesBetweenSelection.length === 0 && (
              <span className="text-amber-400/85">
                (이 조회로 받은 그래프에 두 노드 사이 엣지 없음 — 범위·새로고침 확인)
              </span>
            )}
            {selectedNodes.length === 2 && edgesBetweenSelection.length > 0 && (
              <span className="text-slate-500 dark:text-white/35">
                사이 엣지 {edgesBetweenSelection.length}개
              </span>
            )}
          </div>
          {editInfo && (
            <div className="text-slate-600 dark:text-white/50 text-[11px] w-full">{editInfo}</div>
          )}
        </div>
      )}

      {appliedCaps && (
        <p className="text-[11px] text-slate-600 dark:text-white/35">
          렌더링: nodes {appliedCaps.nodes} / edges {appliedCaps.edges}
        </p>
      )}

      {drawing && drawProgress && (
        <div className="fixed inset-0 pointer-events-none flex items-start justify-center z-[60]">
          <div
            className="
              mt-20 w-[min(560px,92vw)] rounded-xl border px-4 py-3 shadow-lg backdrop-blur-sm
              border-slate-300 bg-white text-slate-900
              dark:border-white/15 dark:bg-[#0f172a]/95 dark:text-slate-100
            "
          >
            <p className="text-xs font-mono leading-relaxed m-0">
              그리는 중… nodes {drawProgress.nodesDone}/{drawProgress.nodesTotal} · edges{" "}
              {drawProgress.edgesDone}/{drawProgress.edgesTotal}
            </p>
          </div>
        </div>
      )}

      <div
        ref={mapDivRef}
        className="w-full min-h-[240px] h-[min(60vh,600px)] max-md:h-[min(52dvh,520px)] rounded-xl border border-neutral-300/50 bg-[#ebebeb] overflow-hidden z-0"
      />
    </div>
  );
}
