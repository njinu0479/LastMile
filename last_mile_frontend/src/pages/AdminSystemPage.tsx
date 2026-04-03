// 관리자 — 백엔드가 보는 CPU·메모리·디스크 + HTTP 메트릭 (컨테이너 기준일 수 있음)

import axios, { type AxiosError } from "axios";
import { useCallback, useEffect, useState } from "react";
import {
  adminAPI,
  type HttpMetricsResponse,
  type SystemStatsResponse,
} from "../api/client";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardHeader } from "../components/ui/card";

function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return "—";
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < u.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v < 10 && i > 0 ? v.toFixed(1) : Math.round(v)} ${u[i]}`;
}

function formatUptime(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return "—";
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}일 ${h}시간`;
  if (h > 0) return `${h}시간 ${m}분`;
  return `${m}분`;
}

function MiniStat({
  label,
  value,
  sub,
  accent,
}: {
  label: string;
  value: string;
  sub?: string;
  accent: "emerald" | "sky" | "amber" | "rose" | "violet";
}) {
  const ring =
    accent === "emerald"
      ? "from-emerald-500/20 to-transparent"
      : accent === "sky"
        ? "from-sky-500/20 to-transparent"
        : accent === "amber"
          ? "from-amber-500/20 to-transparent"
          : accent === "rose"
            ? "from-rose-500/20 to-transparent"
            : "from-violet-500/20 to-transparent";
  const text =
    accent === "emerald"
      ? "text-emerald-300"
      : accent === "sky"
        ? "text-sky-300"
        : accent === "amber"
          ? "text-amber-300"
          : accent === "rose"
            ? "text-rose-300"
            : "text-violet-300";
  return (
    <div
      className={`relative overflow-hidden rounded-xl border border-white/10 bg-white/[0.03] px-4 py-3 shadow-[inset_0_1px_0_0_rgba(255,255,255,0.04)]`}
    >
      <div className={`pointer-events-none absolute -right-6 -top-6 h-24 w-24 rounded-full bg-gradient-to-br ${ring} blur-2xl`} />
      <p className="text-[10px] uppercase tracking-[0.2em] text-white/35 relative">{label}</p>
      <p className={`text-2xl font-mono font-semibold tabular-nums mt-1 relative ${text}`}>{value}</p>
      {sub && <p className="text-[10px] text-white/30 mt-0.5 relative font-mono">{sub}</p>}
    </div>
  );
}

export default function AdminSystemPage() {
  const [data, setData] = useState<SystemStatsResponse | null>(null);
  const [metrics, setMetrics] = useState<HttpMetricsResponse | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setErr(null);
    try {
      const [st, mt] = await Promise.allSettled([
        adminAPI.getSystemStats(),
        adminAPI.getHttpMetrics(),
      ]);

      const errs: string[] = [];

      if (st.status === "fulfilled") setData(st.value.data);
      else {
        setData(null);
        errs.push(
          axios.isAxiosError(st.reason)
            ? summarizeAxios(st.reason as AxiosError, "리소스")
            : "리소스 조회 실패",
        );
      }

      if (mt.status === "fulfilled") setMetrics(mt.value.data);
      else {
        setMetrics(null);
        errs.push(
          axios.isAxiosError(mt.reason)
            ? summarizeAxios(mt.reason as AxiosError, "HTTP 메트릭")
            : "메트릭 조회 실패",
        );
      }

      setErr(errs.length ? errs.join(" · ") : null);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : "불러오기 실패");
      setData(null);
      setMetrics(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const id = window.setInterval(() => void load(), 1_000);
    return () => window.clearInterval(id);
  }, [load]);

  return (
    <div className="flex flex-col gap-6 p-4 md:p-8 max-w-6xl mx-auto w-full">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold text-white/90 tracking-wide">서버 리소스</h1>
          <p className="text-xs text-white/40 mt-1 leading-relaxed">
            Docker로 띄운 경우 값은 보통 <span className="text-amber-400/90">컨테이너</span> 기준이며,
            호스트 전체와 다를 수 있습니다.
          </p>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="border-white/20 bg-white/5 text-white/80"
          disabled={loading}
          onClick={() => void load()}
        >
          {loading ? "갱신 중…" : "지금 갱신"}
        </Button>
      </div>

      {err && (
        <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {err}
        </div>
      )}

      {metrics && (
        <section className="space-y-3">
          <h2 className="text-xs text-white/35 tracking-[0.25em] uppercase font-medium">HTTP 트래픽</h2>
          <p className="text-[10px] text-white/25 -mt-1">
            최근 {metrics.window_sec}초 창 · 관리자 대시보드 폴링(/system/stats 등)은 제외
          </p>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <MiniStat
              label="요청/초 (이번 초)"
              value={metrics.requests_per_sec_instant.toFixed(1)}
              sub="현재 UTC 초 기준"
              accent="emerald"
            />
            <MiniStat
              label="요청/초 (평균)"
              value={metrics.requests_per_sec_avg.toFixed(2)}
              sub={`${metrics.requests_in_window}건 / ${metrics.window_sec}s`}
              accent="sky"
            />
            <MiniStat
              label="에러율"
              value={`${metrics.error_rate_percent.toFixed(2)}%`}
              sub={`4xx·5xx ${metrics.errors_in_window}건`}
              accent={metrics.error_rate_percent > 5 ? "rose" : "amber"}
            />
            <MiniStat
              label="응답 시간"
              value={`${metrics.avg_latency_ms.toFixed(1)} ms`}
              sub={`p(max) ${metrics.max_latency_ms.toFixed(1)} ms`}
              accent="violet"
            />
          </div>
        </section>
      )}

      {data?.warnings && data.warnings.length > 0 && (
        <div className="rounded-lg border border-amber-500/25 bg-amber-500/10 px-4 py-3 text-xs text-amber-100/90 space-y-1">
          {data.warnings.map((w) => (
            <p key={w}>{w}</p>
          ))}
        </div>
      )}

      {data && (
        <div className="grid gap-4 sm:grid-cols-2">
          <Card className="border-white/10 bg-white/[0.03]">
            <CardHeader className="pb-2 text-xs text-white/40 tracking-widest">호스트</CardHeader>
            <CardContent className="text-sm text-white/80 space-y-1 font-mono">
              <p>
                <span className="text-white/45">이름</span> {data.hostname || "—"}
              </p>
              <p>
                <span className="text-white/45">가동</span> {formatUptime(data.uptime_seconds)}
              </p>
              <p>
                <span className="text-white/45">OS</span> {data.os} / {data.platform}
              </p>
              {data.kernel_version && (
                <p className="text-white/50 text-xs truncate" title={data.kernel_version}>
                  {data.kernel_version}
                </p>
              )}
            </CardContent>
          </Card>

          <Card className="border-white/10 bg-white/[0.03]">
            <CardHeader className="pb-2 text-xs text-white/40 tracking-widest">CPU</CardHeader>
            <CardContent className="text-sm text-white/80 space-y-2">
              <p className="text-2xl font-mono text-[#4ade80]">
                {data.cpu_percent_avg != null ? `${data.cpu_percent_avg.toFixed(1)}%` : "—"}
                <span className="text-xs text-white/35 ml-2">평균</span>
              </p>
              {data.cpu_percent_per_core && data.cpu_percent_per_core.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {data.cpu_percent_per_core.map((p, i) => (
                    <span
                      key={i}
                      className="text-[10px] font-mono px-1.5 py-0.5 rounded bg-white/5 text-white/60"
                      title={`코어 ${i + 1}`}
                    >
                      {p.toFixed(0)}%
                    </span>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>

          <Card className="border-white/10 bg-white/[0.03]">
            <CardHeader className="pb-2 text-xs text-white/40 tracking-widest">메모리</CardHeader>
            <CardContent className="text-sm text-white/80 space-y-1">
              <p className="text-xl font-mono text-sky-300/90">
                {data.mem_used_percent != null ? `${data.mem_used_percent.toFixed(1)}%` : "—"}
              </p>
              <p className="text-xs text-white/45 font-mono">
                {formatBytes(data.mem_used_bytes)} / {formatBytes(data.mem_total_bytes)}
              </p>
              {data.swap_total_bytes > 0 && (
                <p className="text-xs text-white/35 font-mono pt-1">
                  스왑 {data.swap_used_percent.toFixed(1)}% — {formatBytes(data.swap_used_bytes)} /{" "}
                  {formatBytes(data.swap_total_bytes)}
                </p>
              )}
            </CardContent>
          </Card>

          <Card className="border-white/10 bg-white/[0.03]">
            <CardHeader className="pb-2 text-xs text-white/40 tracking-widest">디스크</CardHeader>
            <CardContent className="text-sm text-white/80 space-y-1">
              <p className="text-xs text-white/45">{data.disk_path || "/"}</p>
              <p className="text-xl font-mono text-violet-300/90">
                {data.disk_used_percent != null ? `${data.disk_used_percent.toFixed(1)}%` : "—"}
              </p>
              <p className="text-xs text-white/45 font-mono">
                {formatBytes(data.disk_used_bytes)} / {formatBytes(data.disk_total_bytes)}
              </p>
            </CardContent>
          </Card>

          <Card className="border-white/10 bg-white/[0.03] sm:col-span-2">
            <CardHeader className="pb-2 text-xs text-white/40 tracking-widest">Go 런타임</CardHeader>
            <CardContent className="text-xs text-white/55 font-mono flex flex-wrap gap-x-6 gap-y-1">
              <span>Alloc {formatBytes(data.go_alloc_bytes)}</span>
              <span>Sys {formatBytes(data.go_sys_bytes)}</span>
              <span>goroutine {data.go_num_goroutine}</span>
              <span className="text-white/30 ml-auto">{data.collected_at}</span>
            </CardContent>
          </Card>
        </div>
      )}
    </div>
  );
}

function summarizeAxios(e: AxiosError, label: string): string {
  const st = e.response?.status;
  const d = e.response?.data;
  const bodyErr =
    d && typeof d === "object" && d !== null && "error" in d
      ? String((d as { error: unknown }).error)
      : "";
  if (st === 404) return `${label}: 404 (API 없음)`;
  if (bodyErr) return `${label}: ${st ?? ""} ${bodyErr}`.trim();
  if (st) return `${label}: ${st} ${e.response?.statusText ?? ""}`.trim();
  return `${label}: ${e.message}`;
}
