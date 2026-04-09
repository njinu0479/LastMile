import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { spatialAPI } from "../api/client";
import { loadNaverMapScript } from "../lib/loadNaverMapScript";
import { Card, CardContent } from "../components/ui/card";
import { Button } from "../components/ui/button";
import { Textarea } from "../components/ui/textarea";
import { Label } from "../components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select";

type GatewayType = "shortcut" | "entrance" | "underground" | "park_gate";
type GatewayStatus = "pending" | "approved" | "rejected";

type GatewayCoord = { lat: number; lng: number };

interface PendingGateway {
  id: string;
  lat: number;
  lng: number;
  type: GatewayType;
  status: GatewayStatus;
  properties?: Record<string, unknown>;
  created_at?: string;
  updated_at?: string;
  decision_reason?: string;
  decision_at?: string;
}

const GATEWAY_LABEL: Record<string, string> = {
  shortcut: "지름길",
  entrance: "쪽문/출입구",
  underground: "지하도 출입구",
  park_gate: "공원 출입구",
};

export default function AdminGatewaysPage() {
  const mapRef = useRef<HTMLDivElement>(null);
  const naverMapRef = useRef<naver.maps.Map | null>(null);
  const polylineRef = useRef<naver.maps.Polyline | null>(null);
  const markerRef = useRef<naver.maps.Marker | null>(null);
  const startMarkerRef = useRef<naver.maps.Marker | null>(null);
  const endMarkerRef = useRef<naver.maps.Marker | null>(null);

  const [pendingList, setPendingList] = useState<PendingGateway[]>([]);
  const [statusFilter, setStatusFilter] = useState<"pending" | "approved" | "rejected" | "all">(
    "pending",
  );
  const [listLoading, setListLoading] = useState(false);
  const [listError, setListError] = useState<string>("");
  const [processingId, setProcessingId] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [reason, setReason] = useState("");

  const selected = useMemo(
    () => pendingList.find((g) => g.id === selectedId) ?? null,
    [pendingList, selectedId],
  );

  const loadPending = useCallback(async () => {
    setListLoading(true);
    setListError("");
    try {
      const { data } = await spatialAPI.getGateways(statusFilter);
      setPendingList((data.gateways ?? []) as PendingGateway[]);
      if (!selectedId && (data.gateways ?? []).length > 0)
        setSelectedId((data.gateways ?? [])[0]!.id);
    } catch (err: unknown) {
      const msg =
        (err as { response?: { data?: { error?: string } } })?.response?.data?.error ??
        "대기 목록을 불러오지 못했습니다";
      setListError(msg);
      setPendingList([]);
    } finally {
      setListLoading(false);
    }
  }, [selectedId, statusFilter]);

  useEffect(() => {
    loadPending();
  }, [loadPending]);

  // 지도 SDK 동적 로드 + 초기화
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
      });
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

  // 선택된 제보를 지도에 표시 (path_coords 있으면 폴리라인, 없으면 대표점)
  useEffect(() => {
    const map = naverMapRef.current;
    if (!map || typeof window.naver === "undefined") return;

    if (polylineRef.current) {
      polylineRef.current.setMap(null);
      polylineRef.current = null;
    }
    if (markerRef.current) {
      markerRef.current.setMap(null);
      markerRef.current = null;
    }
    if (startMarkerRef.current) {
      startMarkerRef.current.setMap(null);
      startMarkerRef.current = null;
    }
    if (endMarkerRef.current) {
      endMarkerRef.current.setMap(null);
      endMarkerRef.current = null;
    }

    if (!selected) return;

    const raw = selected.properties?.["path_coords"];
    const coords: GatewayCoord[] | null = Array.isArray(raw) ? (raw as GatewayCoord[]) : null;

    if (coords && coords.length >= 2) {
      const path = coords.map((p) => new window.naver.maps.LatLng(p.lat, p.lng));
      polylineRef.current = new window.naver.maps.Polyline({
        map,
        path,
        strokeColor: "#4ade80",
        strokeWeight: 5,
        strokeOpacity: 0.95,
      });
      // 경로 전체가 화면에 적절히 보이도록 bounds fit
      const bounds = new window.naver.maps.LatLngBounds(path[0]!, path[0]!);
      path.forEach((pt) => bounds.extend(pt));
      // 너무 꽉 차게 확대되지 않도록 여유 패딩을 준다.
      map.fitBounds(bounds, { top: 130, right: 130, bottom: 130, left: 130 });

      const start = coords[0]!;
      const end = coords[coords.length - 1]!;
      startMarkerRef.current = new window.naver.maps.Marker({
        map,
        position: new window.naver.maps.LatLng(start.lat, start.lng),
        icon: {
          content: `<div style="width:12px;height:12px;border-radius:50%;background:#fbbf24;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(251,191,36,0.22);"></div>`,
          anchor: new window.naver.maps.Point(6, 6),
        },
      });
      endMarkerRef.current = new window.naver.maps.Marker({
        map,
        position: new window.naver.maps.LatLng(end.lat, end.lng),
        icon: {
          content: `<div style="width:12px;height:12px;border-radius:50%;background:#4ade80;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(74,222,128,0.22);"></div>`,
          anchor: new window.naver.maps.Point(6, 6),
        },
      });
      return;
    }

    const pos = new window.naver.maps.LatLng(selected.lat, selected.lng);
    map.setCenter(pos);
    map.setZoom(15, true);
    markerRef.current = new window.naver.maps.Marker({
      map,
      position: pos,
      icon: {
        content: `<div style="width:12px;height:12px;border-radius:50%;background:#fbbf24;border:2px solid #0a0f1e;box-shadow:0 0 0 4px rgba(251,191,36,0.22);"></div>`,
        anchor: new window.naver.maps.Point(6, 6),
      },
    });
  }, [selected]);

  const handleApprove = async (id: string) => {
    setProcessingId(id);
    try {
      await spatialAPI.approveGateway(id, reason || undefined);
      setReason("");
      await loadPending();
    } finally {
      setProcessingId(null);
    }
  };

  const handleReject = async (id: string) => {
    setProcessingId(id);
    try {
      await spatialAPI.rejectGateway(id, reason || undefined);
      setReason("");
      await loadPending();
    } finally {
      setProcessingId(null);
    }
  };

  return (
    <div className="h-screen flex flex-col md:flex-row bg-[hsl(var(--background))]">
      <aside className="w-full md:w-96 flex-shrink-0 flex flex-col border-r border-slate-200/90 dark:border-white/10 overflow-y-auto">
        <div className="p-6 border-b border-slate-200/70 dark:border-white/5">
          <h2 className="text-slate-500 dark:text-white/60 text-xs tracking-[0.3em] mb-1">
            지름길 승인 대시보드
          </h2>
          <p className="text-slate-500 dark:text-white/20 text-[10px]">
            대기 제보를 확인하고 승인/거절할 수 있습니다
          </p>
        </div>

        <div className="px-6 py-4 border-b border-slate-200/70 dark:border-white/5 flex items-center justify-between">
          <span className="text-slate-500 dark:text-white/30 text-[10px] tracking-widest">
            {statusFilter === "pending"
              ? `대기 중 ${pendingList.filter((p) => p.status === "pending").length}건`
              : statusFilter === "all"
                ? `전체 ${pendingList.length}건`
                : statusFilter === "approved"
                  ? `승인 ${pendingList.length}건`
                  : `반려 ${pendingList.length}건`}
          </span>
          <div className="flex items-center gap-2">
            <div className="w-[92px]">
              <Select
                value={statusFilter}
                onValueChange={(v) => setStatusFilter(v as typeof statusFilter)}
              >
                <SelectTrigger>
                  <SelectValue placeholder="대기" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="pending">대기</SelectItem>
                  <SelectItem value="approved">승인</SelectItem>
                  <SelectItem value="rejected">반려</SelectItem>
                  <SelectItem value="all">전체</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <button
              onClick={loadPending}
              className="text-slate-500 hover:text-slate-800 dark:text-white/20 dark:hover:text-white/50 text-[10px] transition-all"
            >
              새로고침 ↺
            </button>
          </div>
        </div>

        {listLoading ? (
          <div className="flex-1 flex items-center justify-center">
            <div className="w-6 h-6 border-2 border-slate-200 border-t-[#4ade80]/60 dark:border-white/10 rounded-full animate-spin" />
          </div>
        ) : listError ? (
          <div className="flex-1 flex items-center justify-center p-6">
            <p className="text-red-400/70 text-xs border border-red-500/20 bg-red-500/5 rounded-lg px-3 py-2">
              {listError}
            </p>
          </div>
        ) : pendingList.length === 0 ? (
          <div className="flex-1 flex items-center justify-center">
            <p className="text-slate-500 dark:text-white/20 text-xs">대기 중인 제보가 없습니다</p>
          </div>
        ) : (
          <div className="flex-1 overflow-y-auto p-4 flex flex-col gap-3">
            {pendingList.map((gw) => (
              <button
                key={gw.id}
                onClick={() => setSelectedId(gw.id)}
                className={`text-left border rounded-xl p-4 transition-all ${
                  selectedId === gw.id
                    ? "border-[#4ade80]/30 bg-[#4ade80]/[0.08] dark:bg-[#4ade80]/[0.04]"
                    : "border-slate-200 bg-slate-50 hover:border-slate-300 dark:border-white/5 dark:bg-white/[0.02] dark:hover:border-white/10"
                }`}
              >
                <div className="flex items-center justify-between mb-1">
                  <span className="text-slate-800 dark:text-white/70 text-xs">
                    {GATEWAY_LABEL[gw.type] ?? gw.type}
                  </span>
                  <span
                    className={`text-[10px] px-2 py-0.5 rounded border ${
                      gw.status === "pending"
                        ? "text-[#fbbf24] border-[#fbbf24]/30 bg-[#fbbf24]/5"
                        : gw.status === "approved"
                          ? "text-[#4ade80] border-[#4ade80]/30 bg-[#4ade80]/5"
                          : "text-red-400 border-red-400/30 bg-red-400/5"
                    }`}
                  >
                    {gw.status === "pending"
                      ? "검토 중"
                      : gw.status === "approved"
                        ? "승인됨"
                        : "거절됨"}
                  </span>
                </div>
                <div className="text-slate-500 dark:text-white/30 text-[10px] font-mono">
                  {gw.lat.toFixed(5)}, {gw.lng.toFixed(5)}
                </div>
                {typeof gw.properties?.["remark"] === "string" &&
                  (gw.properties["remark"] as string).trim() !== "" && (
                    <div className="mt-2 text-slate-600 dark:text-white/45 text-[10px]">
                      비고: {String(gw.properties["remark"])}
                    </div>
                  )}
                {gw.status !== "pending" && gw.decision_reason && (
                  <div className="mt-1 text-slate-600 dark:text-white/45 text-[10px]">
                    사유: {gw.decision_reason}
                  </div>
                )}
                <div className="mt-2 text-slate-500 dark:text-white/25 text-[10px] flex flex-wrap gap-x-3 gap-y-1">
                  {gw.created_at && (
                    <span>생성 {new Date(gw.created_at).toLocaleString("ko-KR")}</span>
                  )}
                  {gw.status !== "pending" && (gw.decision_at || gw.updated_at) && (
                    <span>
                      {gw.status === "approved" ? "승인" : "반려"}{" "}
                      {new Date(gw.decision_at ?? gw.updated_at!).toLocaleString("ko-KR")}
                    </span>
                  )}
                </div>
              </button>
            ))}
          </div>
        )}

        <div className="p-6 border-t border-slate-200/90 dark:border-white/10">
          <Card>
            <CardContent className="p-4 flex flex-col gap-3">
              <Label className="text-slate-500 dark:text-white/30 text-[10px] tracking-widest">
                사유 (선택)
              </Label>
              <Textarea
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                placeholder="거절 사유 또는 비고를 입력"
                rows={3}
                className="bg-white border-slate-200 text-slate-900 placeholder:text-slate-400 dark:bg-white/[0.02] dark:border-white/10 dark:text-white dark:placeholder:text-white/20"
              />
              <div className="flex gap-2">
                <Button
                  className="flex-1"
                  disabled={
                    !selected || selected.status !== "pending" || processingId === selected?.id
                  }
                  onClick={() => selected && handleApprove(selected.id)}
                >
                  승인
                </Button>
                <Button
                  variant="destructive"
                  className="flex-1"
                  disabled={
                    !selected || selected.status !== "pending" || processingId === selected?.id
                  }
                  onClick={() => selected && handleReject(selected.id)}
                >
                  거절
                </Button>
              </div>
            </CardContent>
          </Card>
        </div>
      </aside>

      <div className="flex-1 relative">
        <div ref={mapRef} className="w-full h-full" />
        {!selected && (
          <div className="absolute bottom-6 left-1/2 -translate-x-1/2 bg-slate-900/85 backdrop-blur-sm text-white text-xs px-4 py-2 rounded-full border border-slate-600 dark:bg-black/60 dark:border-white/10">
            왼쪽 목록에서 제보를 선택하세요
          </div>
        )}
      </div>
    </div>
  );
}
