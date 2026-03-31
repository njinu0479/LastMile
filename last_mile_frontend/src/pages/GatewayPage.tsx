// src/pages/GatewayPage.tsx
// Last Mile — 지름길 제보 (일반 유저) / 지름길 관리 (어드민)
//
// 유저:  지도 클릭 → 지름길 위치/유형 선택 → 제보
// 어드민: 대기 중인 제보 목록 확인 → 승인/거절

import { useState, useEffect, useRef, useCallback } from "react";
import { spatialAPI } from "../api/client";
import { useAuth } from "../App";

type GatewayType = "shortcut" | "entrance" | "underground";
type GatewayStatus = "pending" | "approved" | "rejected";

interface PendingGateway {
  id: string;
  lat: number;
  lng: number;
  type: GatewayType;
  status: GatewayStatus;
  properties?: Record<string, unknown>;
}

const GATEWAY_TYPES: { value: GatewayType; label: string; desc: string }[] = [
  { value: "shortcut",    label: "지름길",       desc: "기존 지도에 없는 빠른 경로" },
  { value: "entrance",    label: "쪽문/출입구",   desc: "건물 측면 출입구" },
  { value: "underground", label: "지하도 출입구", desc: "지하보도 연결 통로" },
];

const STATUS_STYLE: Record<GatewayStatus, string> = {
  pending:  "text-[#fbbf24] border-[#fbbf24]/30 bg-[#fbbf24]/5",
  approved: "text-[#4ade80] border-[#4ade80]/30 bg-[#4ade80]/5",
  rejected: "text-red-400   border-red-400/30   bg-red-400/5",
};

const STATUS_LABEL: Record<GatewayStatus, string> = {
  pending:  "검토 중",
  approved: "승인됨",
  rejected: "거절됨",
};

export default function GatewayPage() {
  const { user } = useAuth();
  const isAdmin = user?.role === "admin";

  const mapRef = useRef<HTMLDivElement>(null);
  const naverMapRef = useRef<naver.maps.Map | null>(null);
  const markerRef = useRef<naver.maps.Marker | null>(null);

  const [clickedPos, setClickedPos] = useState<{ lat: number; lng: number } | null>(null);
  const [gatewayType, setGatewayType] = useState<GatewayType>("shortcut");
  const [note, setNote] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [submitMsg, setSubmitMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);

  const [pendingList, setPendingList] = useState<PendingGateway[]>([]);
  const [listLoading, setListLoading] = useState(false);
  const [processingId, setProcessingId] = useState<string | null>(null);

// ── 네이버 지도 초기화 ────────────────────────────────────────
useEffect(() => {
  if (naverMapRef.current) return;

  const initMap = () => {
    if (!mapRef.current || naverMapRef.current) return;

    const map = new window.naver.maps.Map(mapRef.current, {
      center: new window.naver.maps.LatLng(37.5665, 126.978),
      zoom: 15,
    });
    naverMapRef.current = map;

    window.naver.maps.Event.addListener(map, "click", (e: { coord: { lat(): number; lng(): number } }) => {
      const lat = e.coord.lat();
      const lng = e.coord.lng();
      setClickedPos({ lat, lng });
      setSubmitMsg(null);

      if (markerRef.current) {
        markerRef.current.setPosition(new window.naver.maps.LatLng(lat, lng));
      } else {
        markerRef.current = new window.naver.maps.Marker({
          map,
          position: new window.naver.maps.LatLng(lat, lng),
          icon: {
            content: `<div style="width:14px;height:14px;border-radius:50%;background:#4ade80;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(74,222,128,0.3);"></div>`,
            anchor: new window.naver.maps.Point(7, 7),
          },
        });
      }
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

  // ── 어드민: 대기 목록 로드 ────────────────────────────────────
  const loadPending = useCallback(async () => {
    if (!isAdmin) return;
    setListLoading(true);
    try {
      const { data } = await spatialAPI.getPendingGateways();
      setPendingList((data.gateways ?? []) as PendingGateway[]); // as 캐스팅 추가
    } catch {
      // 조용히 실패
    } finally {
      setListLoading(false);
    }
  }, [isAdmin]);

  useEffect(() => { loadPending(); }, [loadPending]);

  // ── 일반 유저: 제보 제출 ──────────────────────────────────────
  const handleReport = async () => {
    if (!clickedPos) return;
    setSubmitting(true);
    try {
      await spatialAPI.reportGateway({
        lat: clickedPos.lat,
        lng: clickedPos.lng,
        type: gatewayType,
        properties: note ? { note } : undefined,
      });
      setSubmitMsg({ type: "ok", text: "제보가 접수되었습니다. 관리자 검토 후 반영됩니다." });
      setClickedPos(null);
      setNote("");
      markerRef.current?.setMap(null);
      markerRef.current = null;
    } catch {
      setSubmitMsg({ type: "err", text: "제보 접수에 실패했습니다." });
    } finally {
      setSubmitting(false);
    }
  };

  // ── 어드민: 승인/거절 ─────────────────────────────────────────
  const handleApprove = async (id: string) => {
    setProcessingId(id);
    try {
      await spatialAPI.approveGateway(id);
      await loadPending();
    } finally {
      setProcessingId(null);
    }
  };

  const handleReject = async (id: string) => {
    setProcessingId(id);
    try {
      await spatialAPI.rejectGateway(id);
      await loadPending();
    } finally {
      setProcessingId(null);
    }
  };

  return (
    <div className="h-screen flex flex-col md:flex-row bg-[#0a0f1e] font-['IBM_Plex_Mono',monospace]">
      {/* ── 좌측 패널 ── */}
      <aside className="w-full md:w-80 flex-shrink-0 flex flex-col border-r border-white/5 overflow-y-auto">
        {/* 헤더 */}
        <div className="p-6 border-b border-white/5">
          <h2 className="text-white/60 text-xs tracking-[0.3em] mb-1">
            {isAdmin ? "지름길 관리" : "지름길 제보"}
          </h2>
          <p className="text-white/20 text-[10px]">
            {isAdmin
              ? "유저 제보를 검토하고 승인 또는 거절하세요"
              : "지도를 클릭하여 새 지름길 위치를 선택하세요"}
          </p>
        </div>

        {/* ── 일반 유저 폼 ── */}
        {!isAdmin && (
          <div className="p-6 flex flex-col gap-4">
            {/* 선택된 위치 */}
            <div className="bg-white/[0.03] border border-white/5 rounded-lg p-4">
              <p className="text-white/30 text-[10px] tracking-widest mb-2">
                선택 위치
              </p>
              {clickedPos ? (
                <div className="text-[#4ade80] text-xs font-mono">
                  <div>위도: {clickedPos.lat.toFixed(6)}</div>
                  <div>경도: {clickedPos.lng.toFixed(6)}</div>
                </div>
              ) : (
                <p className="text-white/20 text-xs">지도를 클릭해주세요</p>
              )}
            </div>

            {/* 유형 선택 */}
            <div>
              <p className="text-white/30 text-[10px] tracking-widest mb-3">
                지름길 유형
              </p>
              <div className="flex flex-col gap-2">
                {GATEWAY_TYPES.map(({ value, label, desc }) => (
                  <button
                    key={value}
                    onClick={() => setGatewayType(value)}
                    className={`p-3 rounded-lg border text-left transition-all ${
                      gatewayType === value
                        ? "border-[#4ade80]/40 bg-[#4ade80]/5 text-[#4ade80]"
                        : "border-white/5 text-white/30 hover:border-white/10"
                    }`}
                  >
                    <div className="text-xs font-bold mb-0.5">{label}</div>
                    <div className="text-[10px] opacity-60">{desc}</div>
                  </button>
                ))}
              </div>
            </div>

            {/* 메모 */}
            <div>
              <label className="block text-white/30 text-[10px] tracking-widest mb-2">
                메모 (선택)
              </label>
              <textarea
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="ex) 아파트 단지 뒷편 쪽문, 평일 07~22시 개방"
                rows={3}
                className="w-full bg-white/5 border border-white/10 rounded-lg px-3 py-2.5 text-white text-xs placeholder-white/20 focus:outline-none focus:border-white/20 resize-none"
              />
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
            <button
              onClick={handleReport}
              disabled={!clickedPos || submitting}
              className="w-full bg-[#4ade80] text-[#0a0f1e] font-bold text-xs tracking-widest py-3 rounded-lg hover:bg-[#86efac] active:scale-[0.98] transition-all disabled:opacity-30 disabled:cursor-not-allowed"
            >
              {submitting ? "제보 중..." : "지름길 제보하기 →"}
            </button>
          </div>
        )}

        {/* ── 어드민 패널 ── */}
        {isAdmin && (
          <div className="flex flex-col flex-1">
            <div className="px-6 py-4 border-b border-white/5 flex items-center justify-between">
              <span className="text-white/30 text-[10px] tracking-widest">
                대기 중 {pendingList.length}건
              </span>
              <button
                onClick={loadPending}
                className="text-white/20 text-[10px] hover:text-white/50 transition-all"
              >
                새로고침 ↺
              </button>
            </div>

            {listLoading ? (
              <div className="flex-1 flex items-center justify-center">
                <div className="w-6 h-6 border-2 border-white/10 border-t-[#4ade80]/60 rounded-full animate-spin" />
              </div>
            ) : pendingList.length === 0 ? (
              <div className="flex-1 flex items-center justify-center">
                <p className="text-white/20 text-xs">대기 중인 제보가 없습니다</p>
              </div>
            ) : (
              <div className="flex-1 overflow-y-auto p-4 flex flex-col gap-3">
                {pendingList.map((gw) => (
                  <div
                    key={gw.id}
                    className="border border-white/5 rounded-xl p-4 bg-white/[0.02]"
                  >
                    <div className="flex items-center justify-between mb-2">
                      <span className="text-white/70 text-xs">
                        {GATEWAY_TYPES.find((t) => t.value === gw.type)?.label ?? gw.type}
                      </span>
                      <span
                        className={`text-[10px] px-2 py-0.5 rounded border ${STATUS_STYLE[gw.status]}`}
                      >
                        {STATUS_LABEL[gw.status]}
                      </span>
                    </div>
                    <div className="text-white/30 text-[10px] font-mono mb-3">
                      {gw.lat.toFixed(5)}, {gw.lng.toFixed(5)}
                    </div>
                    {gw.status === "pending" && (
                      <div className="flex gap-2">
                        <button
                          onClick={() => handleApprove(gw.id)}
                          disabled={processingId === gw.id}
                          className="flex-1 py-1.5 text-[10px] tracking-widest rounded-lg bg-[#4ade80]/10 text-[#4ade80] hover:bg-[#4ade80]/20 transition-all disabled:opacity-50"
                        >
                          승인
                        </button>
                        <button
                          onClick={() => handleReject(gw.id)}
                          disabled={processingId === gw.id}
                          className="flex-1 py-1.5 text-[10px] tracking-widest rounded-lg bg-red-500/10 text-red-400 hover:bg-red-500/20 transition-all disabled:opacity-50"
                        >
                          거절
                        </button>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}
      </aside>

      {/* ── 지도 ── */}
      <div className="flex-1 relative">
        <div ref={mapRef} className="w-full h-full" />
        {!clickedPos && !isAdmin && (
          <div className="absolute bottom-6 left-1/2 -translate-x-1/2 bg-black/60 backdrop-blur-sm text-white/50 text-xs px-4 py-2 rounded-full border border-white/10">
            지도를 클릭하여 위치를 선택하세요
          </div>
        )}
      </div>
    </div>
  );
}