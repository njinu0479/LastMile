// src/pages/GatewayPage.tsx
// Last Mile — 지름길 제보
//
// 지도 클릭으로 여러 점(꺾임) 경로를 찍어 제보한다.

import { useEffect, useRef, useState } from "react";
import { spatialAPI } from "../api/client";
import { loadNaverMapScript } from "../lib/loadNaverMapScript";
import { Button } from "../components/ui/button";
import { Card, CardContent } from "../components/ui/card";
import { Label } from "../components/ui/label";
import { Textarea } from "../components/ui/textarea";

type GatewayType = "shortcut" | "entrance" | "underground";

const GATEWAY_TYPES: { value: GatewayType; label: string; desc: string }[] = [
  { value: "shortcut", label: "지름길", desc: "기존 지도에 없는 빠른 경로" },
  { value: "entrance", label: "쪽문/출입구", desc: "건물 측면 출입구" },
  { value: "underground", label: "지하도 출입구", desc: "지하보도 연결 통로" },
];

export default function GatewayPage() {
  const mapRef = useRef<HTMLDivElement>(null);
  const naverMapRef = useRef<naver.maps.Map | null>(null);
  const startMarkerRef = useRef<naver.maps.Marker | null>(null);
  const endMarkerRef = useRef<naver.maps.Marker | null>(null);
  const polylineRef = useRef<naver.maps.Polyline | null>(null);

  const [pathPoints, setPathPoints] = useState<{ lat: number; lng: number }[]>([]);
  const [gatewayType, setGatewayType] = useState<GatewayType>("shortcut");
  const [remark, setRemark] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [submitMsg, setSubmitMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  // 내 제보 기록/제한 정보
  const [pendingCount, setPendingCount] = useState<number | null>(null);
  const [myGateways, setMyGateways] = useState<
    {
      id: string;
      lat: number;
      lng: number;
      type: string;
      status: "pending" | "approved" | "rejected" | string;
      properties?: Record<string, unknown>;
      created_at?: string;
      updated_at?: string;
      decision_reason?: string;
      decision_at?: string;
    }[]
  >([]);
  const [metaLoading, setMetaLoading] = useState(false);
  const [metaError, setMetaError] = useState<string>("");

  const refreshMyMeta = async () => {
    setMetaError("");
    try {
      setMetaLoading(true);
      const [pc, gwRes] = await Promise.all([
        spatialAPI.getMyPendingGatewaysCount(),
        spatialAPI.getMyGateways("all"),
      ]);

      setPendingCount(pc.data.pending_count ?? 0);
      setMyGateways(gwRes.data.gateways ?? []);
    } catch (err: unknown) {
      const msg =
        (err as { response?: { data?: { error?: string } } })?.response?.data?.error ??
        "내 제보 정보를 불러오지 못했습니다";
      setMetaError(msg);
      setPendingCount(null);
    } finally {
      setMetaLoading(false);
    }
  };

  // ── 네이버 지도 SDK 동적 로드 + 초기화 ────────────────────────
  useEffect(() => {
    if (naverMapRef.current) return;
    let cancelled = false;
    let poll: number | null = null;

    const initMap = (): boolean => {
      if (cancelled || !mapRef.current || naverMapRef.current) return false;
      if (typeof window.naver === "undefined") return false;
      const map = new window.naver.maps.Map(mapRef.current, {
        center: new window.naver.maps.LatLng(37.5665, 126.978),
        zoom: 15,
      });
      naverMapRef.current = map;
      window.naver.maps.Event.addListener(
        map,
        "click",
        (e: { coord: { lat(): number; lng(): number } }) => {
          const lat = e.coord.lat();
          const lng = e.coord.lng();
          setPathPoints((prev) => [...prev, { lat, lng }]);
          setSubmitMsg(null);
        },
      );
      return true;
    };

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
      .catch(() => {});

    return () => {
      cancelled = true;
      if (poll !== null) window.clearInterval(poll);
    };
  }, []);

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

  // 내 제보 기록/제한 정보 초기 로딩 + 주기 갱신(승인/반려 반영)
  useEffect(() => {
    void refreshMyMeta();
    const t = window.setInterval(() => {
      void refreshMyMeta();
    }, 15_000);
    return () => window.clearInterval(t);
  }, []);

  // polyline 갱신 (점 추가/삭제/초기화 반영)
  useEffect(() => {
    const map = naverMapRef.current;
    if (!map || typeof window.naver === "undefined") return;

    // 마커 초기화
    if (startMarkerRef.current) {
      startMarkerRef.current.setMap(null);
      startMarkerRef.current = null;
    }
    if (endMarkerRef.current) {
      endMarkerRef.current.setMap(null);
      endMarkerRef.current = null;
    }

    if (polylineRef.current) {
      polylineRef.current.setMap(null);
      polylineRef.current = null;
    }

    if (pathPoints.length === 0) return;

    const start = pathPoints[0]!;
    const end = pathPoints[pathPoints.length - 1]!;

    // 시작/끝 마커 표시 (서로 다른 색)
    startMarkerRef.current = new window.naver.maps.Marker({
      map,
      position: new window.naver.maps.LatLng(start.lat, start.lng),
      icon: {
        content: `<div style="width:14px;height:14px;border-radius:50%;background:#fbbf24;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(251,191,36,0.28);"></div>`,
        anchor: new window.naver.maps.Point(7, 7),
      },
    });

    endMarkerRef.current = new window.naver.maps.Marker({
      map,
      position: new window.naver.maps.LatLng(end.lat, end.lng),
      icon: {
        content: `<div style="width:14px;height:14px;border-radius:50%;background:#4ade80;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(74,222,128,0.28);"></div>`,
        anchor: new window.naver.maps.Point(7, 7),
      },
    });

    if (pathPoints.length < 2) return;

    const path = pathPoints.map((p) => new window.naver.maps.LatLng(p.lat, p.lng));
    polylineRef.current = new window.naver.maps.Polyline({
      map,
      path,
      strokeColor: "#4ade80",
      strokeWeight: 4,
      strokeOpacity: 0.9,
    });

    // 전체 경로가 화면에 보이도록 bounds를 사용해 중앙/줌을 자동 조정한다.
    // (Admin 페이지에서 동일한 방식으로 사용 중)
    const bounds = new window.naver.maps.LatLngBounds(path[0]!, path[0]!);
    path.forEach((pt) => bounds.extend(pt));
    type MapWithFit = naver.maps.Map & {
      fitBounds?: (
        b: naver.maps.LatLngBounds,
        pad?: { top: number; right: number; bottom: number; left: number },
      ) => void;
    };
    const m = map as MapWithFit;
    if (typeof m.fitBounds === "function") {
      m.fitBounds(bounds, { top: 130, right: 130, bottom: 130, left: 130 });
    } else {
      // fitBounds가 없으면 대체로 첫/마지막의 중간점으로 center만 조정한다.
      const first = path[0]!;
      const last = path[path.length - 1]!;
      const center = new window.naver.maps.LatLng(
        (first.lat() + last.lat()) / 2,
        (first.lng() + last.lng()) / 2,
      );
      map.setCenter(center);
    }
  }, [pathPoints]);

  // ── 일반 유저: 제보 제출 ──────────────────────────────────────
  const handleReport = async () => {
    if (pathPoints.length < 2) {
      setSubmitMsg({ type: "err", text: "지도를 클릭해서 최소 2개의 점을 찍어주세요." });
      return;
    }
    if (pendingCount !== null && pendingCount >= 5) {
      setSubmitMsg({
        type: "err",
        text: "대기 중 제보가 5개에 도달했습니다. 승인/반려 후에 다시 시도해주세요.",
      });
      return;
    }
    setSubmitting(true);
    try {
      await spatialAPI.reportGateway({
        path_coords: pathPoints,
        type: gatewayType,
        properties: remark.trim() ? { remark: remark.trim() } : undefined,
      });
      setSubmitMsg({ type: "ok", text: "제보가 접수되었습니다. 관리자 검토 후 반영됩니다." });
      setPathPoints([]);
      setRemark("");
      await refreshMyMeta();
      startMarkerRef.current?.setMap(null);
      startMarkerRef.current = null;
      endMarkerRef.current?.setMap(null);
      endMarkerRef.current = null;
    } catch (err: unknown) {
      const e = err as { response?: { data?: { error?: string } } };
      const msg = e?.response?.data?.error;
      setSubmitMsg({ type: "err", text: msg ? `제보 실패: ${msg}` : "제보 접수에 실패했습니다." });
    } finally {
      setSubmitting(false);
    }
  };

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
        {/* 헤더 */}
        <div className="p-6 border-b border-slate-200/70 dark:border-white/5">
          <h2 className="text-slate-500 dark:text-white/60 text-xs tracking-[0.3em] mb-1">지름길 제보</h2>
          <p className="text-slate-500 dark:text-white/20 text-[10px]">
            지도를 클릭해서 지름길이 꺾이는 지점을 포함해 여러 점으로 찍어주세요
          </p>
        </div>

        <div className="p-6 flex flex-col gap-4">
          {/* 제보 제한/기록 */}
          <Card>
            <CardContent className="p-4 flex flex-col gap-2">
              <div className="text-slate-500 dark:text-white/30 text-[10px] tracking-widest mb-1">
                제보 제한 / 기록
              </div>

              <div className="text-xs text-slate-700 dark:text-white/70 flex items-center justify-between">
                <span>대기 중</span>
                <span className="font-mono">
                  {pendingCount === null ? "…" : `${pendingCount}/5`}
                </span>
              </div>
              <div className="text-slate-500 dark:text-white/20 text-[10px] leading-relaxed">
                승인/반려가 나면 자동으로 다시 제보할 수 있어요.
              </div>

              {metaError && (
                <div className="text-red-400/80 text-[10px] border border-red-500/20 bg-red-500/5 rounded-lg px-3 py-2">
                  {metaError}
                </div>
              )}

              <div
                className="mt-1 flex flex-col gap-2 max-h-[220px] overflow-y-auto
                  [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
              >
                {myGateways.length === 0 ? (
                  <p className="text-slate-500 dark:text-white/20 text-xs">아직 제보 기록이 없습니다.</p>
                ) : (
                  myGateways.slice(0, 8).map((gw) => {
                    const statusText =
                      gw.status === "pending"
                        ? "검토 중"
                        : gw.status === "approved"
                          ? "승인됨"
                          : "거절됨";
                    const statusClass =
                      gw.status === "pending"
                        ? "text-[#fbbf24] border-[#fbbf24]/30 bg-[#fbbf24]/5"
                        : gw.status === "approved"
                          ? "text-[#22c55e] border-[#22c55e]/30 bg-[#22c55e]/5"
                          : "text-red-400 border-red-400/30 bg-red-400/5";

                    const remarkText =
                      typeof gw.properties?.["remark"] === "string"
                        ? String(gw.properties["remark"]).trim()
                        : "";

                    const coords = Array.isArray(gw.properties?.["path_coords"])
                      ? (gw.properties?.["path_coords"] as unknown[])
                          .filter(
                            (p) => typeof p === "object" && p !== null && "lat" in p && "lng" in p,
                          )
                          .map((p) => {
                            const pp = p as { lat?: unknown; lng?: unknown };
                            const lat = typeof pp.lat === "number" ? pp.lat : Number(pp.lat);
                            const lng = typeof pp.lng === "number" ? pp.lng : Number(pp.lng);
                            return { lat, lng };
                          })
                          .filter((p) => Number.isFinite(p.lat) && Number.isFinite(p.lng))
                      : [];

                    return (
                      <button
                        key={gw.id}
                        className="text-left border rounded-xl p-3 transition-all bg-slate-50 hover:bg-slate-100 border-slate-200 dark:bg-white/[0.02] dark:hover:bg-white/[0.03] dark:border-white/5"
                        type="button"
                      >
                        <div className="flex items-center justify-between gap-2 mb-1">
                          <span className="text-slate-800 dark:text-white/70 text-xs">
                            {GATEWAY_TYPES.find((t) => t.value === gw.type)?.label ?? gw.type}
                          </span>
                          <span className={`text-[10px] px-2 py-0.5 rounded border ${statusClass}`}>
                            {statusText}
                          </span>
                        </div>
                        <div className="text-slate-500 dark:text-white/30 text-[10px] font-mono">
                          {gw.created_at
                            ? new Date(gw.created_at).toLocaleDateString("ko-KR")
                            : "—"}
                        </div>
                        {remarkText && (
                          <div className="mt-1 text-slate-600 dark:text-white/45 text-[10px] truncate">
                            비고: {remarkText}
                          </div>
                        )}
                        {gw.status !== "pending" && gw.decision_reason && (
                          <div className="mt-1 text-slate-600 dark:text-white/45 text-[10px]">
                            사유: {gw.decision_reason}
                          </div>
                        )}
                        {coords.length > 0 && (
                          <div className="mt-1 text-slate-500 dark:text-white/25 text-[10px] font-mono">
                            경로 점: {coords.length}개
                            <div className="mt-0.5">
                              시작: {coords[0]!.lat.toFixed(5)}, {coords[0]!.lng.toFixed(5)}
                            </div>
                            <div>
                              끝: {coords[coords.length - 1]!.lat.toFixed(5)},{" "}
                              {coords[coords.length - 1]!.lng.toFixed(5)}
                            </div>
                          </div>
                        )}
                      </button>
                    );
                  })
                )}
              </div>

              {myGateways.length > 8 && (
                <div className="text-slate-500 dark:text-white/20 text-[10px] mt-1">
                  최근 8개만 표시됩니다.
                </div>
              )}

              {metaLoading && (
                <div className="text-slate-500 dark:text-white/20 text-[10px]">업데이트 중…</div>
              )}
            </CardContent>
          </Card>

          {/* 선택된 위치 */}
          <Card>
            <CardContent className="p-4">
              <p className="text-slate-500 dark:text-white/30 text-[10px] tracking-widest mb-2">
                선택 위치
              </p>
              {pathPoints.length > 0 ? (
                <div className="text-[#4ade80] text-xs font-mono">
                  <div>점 개수: {pathPoints.length}개</div>
                  <div className="text-[#fbbf24]">
                    시작: {pathPoints[0]!.lat.toFixed(6)}, {pathPoints[0]!.lng.toFixed(6)}
                  </div>
                  <div className="text-[#4ade80]">
                    끝: {pathPoints[pathPoints.length - 1]!.lat.toFixed(6)},{" "}
                    {pathPoints[pathPoints.length - 1]!.lng.toFixed(6)}
                  </div>
                </div>
              ) : (
                <p className="text-slate-500 dark:text-white/20 text-xs">지도를 클릭해주세요</p>
              )}
            </CardContent>
          </Card>

          <div className="flex gap-2">
            <Button
              variant="outline"
              className="flex-1 border-slate-200 text-slate-600 hover:bg-slate-100 dark:border-white/10 dark:text-white/60 dark:hover:bg-white/[0.04]"
              disabled={pathPoints.length === 0}
              onClick={() => setPathPoints((prev) => prev.slice(0, -1))}
            >
              마지막 점 삭제
            </Button>
            <Button
              variant="outline"
              className="flex-1 border-slate-200 text-slate-600 hover:bg-slate-100 dark:border-white/10 dark:text-white/60 dark:hover:bg-white/[0.04]"
              disabled={pathPoints.length === 0}
              onClick={() => setPathPoints([])}
            >
              초기화
            </Button>
          </div>

          {/* 유형 선택 */}
          <div>
            <p className="text-slate-500 dark:text-white/30 text-[10px] tracking-widest mb-3">
              지름길 유형
            </p>
            <div className="flex flex-col gap-2">
              {GATEWAY_TYPES.map(({ value, label, desc }) => (
                <button
                  key={value}
                  onClick={() => setGatewayType(value)}
                  className={`p-3 rounded-lg border text-left transition-all ${
                    gatewayType === value
                      ? "border-[#4ade80]/40 bg-[#4ade80]/5 text-[#15803d] dark:text-[#4ade80]"
                      : "border-slate-200 text-slate-500 hover:border-slate-300 dark:border-white/5 dark:text-white/30 dark:hover:border-white/10"
                  }`}
                >
                  <div className="text-xs font-bold mb-0.5">{label}</div>
                  <div className="text-[10px] opacity-60">{desc}</div>
                </button>
              ))}
            </div>
          </div>

          {/* 비고 */}
          <div>
            <Label className="block text-slate-500 dark:text-white/30 text-[10px] tracking-widest mb-2">
              비고 (선택)
            </Label>
            <Textarea
              value={remark}
              onChange={(e) => setRemark(e.target.value)}
              placeholder="ex) 실제로는 쪽문이 여기 있어요 / 평일만 열림 등"
              rows={3}
              className="bg-white border-slate-200 text-slate-900 placeholder:text-slate-400 dark:bg-white/[0.02] dark:border-white/10 dark:text-white dark:placeholder:text-white/20"
            />
            <p className="text-slate-500 dark:text-white/20 text-[10px] mt-2 leading-relaxed">
              비고와 승인/반려 사유는 관리자 대시보드에 함께 표시됩니다.
            </p>
          </div>

          {/* 메시지 */}
          {submitMsg && (
            <p
              className={`text-xs border rounded-lg px-3 py-2 ${
                submitMsg.type === "ok"
                  ? "text-[#4ade80]/80 border-[#4ade80]/20 bg-[#4ade80]/5"
                  : "text-red-400/80 border-red-500/20 bg-red-500/5"
              }`}
            >
              {submitMsg.text}
            </p>
          )}

          {/* 제출 버튼 */}
          <Button
            onClick={handleReport}
            disabled={
              pathPoints.length < 2 || submitting || (pendingCount !== null && pendingCount >= 5)
            }
            className="w-full tracking-widest py-6 rounded-xl disabled:opacity-30"
          >
            {submitting ? "제보 중..." : "지름길 제보하기 →"}
          </Button>
        </div>
      </aside>

      {/* ── 지도 ── */}
      <div className="relative w-full flex-1 min-h-0 max-md:min-h-[min(46dvh,420px)]">
        <div ref={mapRef} className="absolute inset-0 h-full w-full md:relative md:h-full" />
        {pathPoints.length === 0 && (
          <div className="absolute bottom-6 left-1/2 -translate-x-1/2 bg-slate-900/85 backdrop-blur-sm text-white text-xs px-4 py-2 rounded-full border border-slate-600 dark:bg-black/60 dark:border-white/10">
            지도를 클릭해서 경로 점을 2개 이상 찍어주세요
          </div>
        )}
      </div>
    </div>
  );
}
