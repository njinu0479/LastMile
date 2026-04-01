// src/pages/GatewayPage.tsx
// Last Mile — 지름길 제보
//
// 지도 클릭으로 여러 점(꺾임) 경로를 찍어 제보한다.

import { useState, useEffect, useRef } from "react";
import { spatialAPI } from "../api/client";
import { Button } from "../components/ui/button";
import { Card, CardContent } from "../components/ui/card";
import { Label } from "../components/ui/label";
import { Textarea } from "../components/ui/textarea";

type GatewayType = "shortcut" | "entrance" | "underground";

const GATEWAY_TYPES: { value: GatewayType; label: string; desc: string }[] = [
  { value: "shortcut",    label: "지름길",       desc: "기존 지도에 없는 빠른 경로" },
  { value: "entrance",    label: "쪽문/출입구",   desc: "건물 측면 출입구" },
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
      setPathPoints((prev) => {
        return [...prev, { lat, lng }];
      });
      setSubmitMsg(null);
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
      content:
        `<div style="width:14px;height:14px;border-radius:50%;background:#fbbf24;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(251,191,36,0.28);"></div>`,
      anchor: new window.naver.maps.Point(7, 7),
    },
  });

  endMarkerRef.current = new window.naver.maps.Marker({
    map,
    position: new window.naver.maps.LatLng(end.lat, end.lng),
    icon: {
      content:
        `<div style="width:14px;height:14px;border-radius:50%;background:#4ade80;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(74,222,128,0.28);"></div>`,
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
}, [pathPoints]);

  // ── 일반 유저: 제보 제출 ──────────────────────────────────────
  const handleReport = async () => {
    if (pathPoints.length < 2) {
      setSubmitMsg({ type: "err", text: "지도를 클릭해서 최소 2개의 점을 찍어주세요." });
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
    <div className="h-screen flex flex-col md:flex-row bg-[hsl(var(--background))]">
      {/* ── 좌측 패널 ── */}
      <aside className="w-full md:w-80 flex-shrink-0 flex flex-col border-r border-white/10 overflow-y-auto">
        {/* 헤더 */}
        <div className="p-6 border-b border-white/5">
          <h2 className="text-white/60 text-xs tracking-[0.3em] mb-1">
            지름길 제보
          </h2>
          <p className="text-white/20 text-[10px]">
            지도를 클릭해서 지름길이 꺾이는 지점을 포함해 여러 점으로 찍어주세요
          </p>
        </div>

        <div className="p-6 flex flex-col gap-4">
            {/* 선택된 위치 */}
            <Card>
              <CardContent className="p-4">
                <p className="text-white/30 text-[10px] tracking-widest mb-2">
                  선택 위치
                </p>
                {pathPoints.length > 0 ? (
                  <div className="text-[#4ade80] text-xs font-mono">
                    <div>점 개수: {pathPoints.length}개</div>
                    <div className="text-[#fbbf24]">
                      시작: {pathPoints[0]!.lat.toFixed(6)}, {pathPoints[0]!.lng.toFixed(6)}
                    </div>
                    <div className="text-[#4ade80]">
                      끝: {pathPoints[pathPoints.length - 1]!.lat.toFixed(6)}, {pathPoints[pathPoints.length - 1]!.lng.toFixed(6)}
                    </div>
                  </div>
                ) : (
                  <p className="text-white/20 text-xs">지도를 클릭해주세요</p>
                )}
              </CardContent>
            </Card>

            <div className="flex gap-2">
              <Button
                variant="outline"
                className="flex-1 border-white/10 text-white/60 hover:bg-white/[0.04]"
                disabled={pathPoints.length === 0}
                onClick={() => setPathPoints((prev) => prev.slice(0, -1))}
              >
                마지막 점 삭제
              </Button>
              <Button
                variant="outline"
                className="flex-1 border-white/10 text-white/60 hover:bg-white/[0.04]"
                disabled={pathPoints.length === 0}
                onClick={() => setPathPoints([])}
              >
                초기화
              </Button>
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

            {/* 비고 */}
            <div>
              <Label className="block text-white/30 text-[10px] tracking-widest mb-2">
                비고 (선택)
              </Label>
              <Textarea
                value={remark}
                onChange={(e) => setRemark(e.target.value)}
                placeholder="ex) 실제로는 쪽문이 여기 있어요 / 평일만 열림 등"
                rows={3}
                className="bg-white/[0.02] border-white/10 text-white placeholder:text-white/20"
              />
              <p className="text-white/20 text-[10px] mt-2 leading-relaxed">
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
              disabled={pathPoints.length < 2 || submitting}
              className="w-full tracking-widest py-6 rounded-xl disabled:opacity-30"
            >
              {submitting ? "제보 중..." : "지름길 제보하기 →"}
            </Button>
          </div>
      </aside>

      {/* ── 지도 ── */}
      <div className="flex-1 relative">
        <div ref={mapRef} className="w-full h-full" />
        {pathPoints.length === 0 && (
          <div className="absolute bottom-6 left-1/2 -translate-x-1/2 bg-black/60 backdrop-blur-sm text-white/50 text-xs px-4 py-2 rounded-full border border-white/10">
            지도를 클릭해서 경로 점을 2개 이상 찍어주세요
          </div>
        )}
      </div>
    </div>
  );
}