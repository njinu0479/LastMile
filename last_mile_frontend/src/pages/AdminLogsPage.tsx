// 관리자 — 백엔드 in-process 액세스 로그 (진입·새로고침 시 조회, 프로세스 재시작 시 초기화)

import { useCallback, useEffect, useRef, useState } from "react";
import { adminAPI, type AccessLogEntry } from "../api/client";
import { Button } from "../components/ui/button";

function statusTone(st: number): string {
  if (st >= 500) return "text-rose-700 dark:text-rose-400";
  if (st >= 400) return "text-amber-700 dark:text-amber-400";
  if (st >= 300) return "text-sky-700 dark:text-sky-400";
  return "text-emerald-700 dark:text-emerald-400/90";
}

function methodTone(m: string): string {
  switch (m) {
    case "GET":
      return "text-cyan-800 dark:text-cyan-300/80";
    case "POST":
      return "text-violet-800 dark:text-violet-300/80";
    case "PATCH":
      return "text-amber-800 dark:text-amber-200/70";
    case "DELETE":
      return "text-rose-800 dark:text-rose-300/80";
    default:
      return "text-slate-500 dark:text-white/50";
  }
}

export default function AdminLogsPage() {
  const [entries, setEntries] = useState<AccessLogEntry[]>([]);
  const [err, setErr] = useState<string | null>(null);
  const maxIdRef = useRef(0);
  const bottomRef = useRef<HTMLDivElement>(null);
  const stickBottomRef = useRef(true);

  const scrollToBottom = useCallback(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, []);

  const bootstrap = useCallback(async () => {
    setErr(null);
    const { data } = await adminAPI.getAccessLogs({ limit: 400, after_id: 0 });
    const es = data.entries;
    setEntries(es);
    if (es.length) maxIdRef.current = Math.max(...es.map((e) => e.id));
    if (stickBottomRef.current) requestAnimationFrame(scrollToBottom);
  }, [scrollToBottom]);

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  const onScroll = (e: React.UIEvent<HTMLDivElement>) => {
    const el = e.currentTarget;
    const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
    stickBottomRef.current = nearBottom;
  };

  return (
    <div className="flex flex-col gap-4 p-4 md:p-8 max-w-6xl mx-auto w-full min-h-0 flex-1">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold text-slate-900 dark:text-white/90 tracking-wide">
            액세스 로그
          </h1>
          <p className="text-xs text-slate-600 dark:text-white/40 mt-1 leading-relaxed max-w-xl">
            이 인스턴스가 처리한 HTTP 요청만 표시됩니다. 서버 재시작 시 로그가 비어 있으며, 갱신은{" "}
            <strong className="text-slate-800 dark:text-white/55">새로고침</strong>으로 합니다. 관리자
            페이지 자동 조회는 집계에서 제외됩니다.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="border-slate-200 bg-slate-100 text-slate-800 dark:border-white/20 dark:bg-white/5 dark:text-white/80"
            onClick={() => {
              maxIdRef.current = 0;
              setEntries([]);
              void bootstrap();
            }}
          >
            새로고침
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="border-slate-200 bg-slate-100 text-slate-800 dark:border-white/20 dark:bg-white/5 dark:text-white/80"
            onClick={() => scrollToBottom()}
          >
            맨 아래
          </Button>
        </div>
      </div>

      {err && (
        <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-4 py-2 text-sm text-red-800 dark:text-red-200">
          {err}
        </div>
      )}

      <div
        className="
          flex-1 min-h-[320px] md:min-h-[480px] rounded-xl border border-slate-200
          bg-slate-100 shadow-inner overflow-hidden flex flex-col
          dark:border-white/10 dark:bg-[#050810] dark:shadow-[inset_0_0_0_1px_rgba(255,255,255,0.03)]
        "
      >
        <div className="flex items-center gap-2 px-3 py-2 border-b border-slate-200 bg-slate-200/60 dark:border-white/10 dark:bg-white/[0.02]">
          <span className="relative inline-flex rounded-full h-2 w-2 bg-emerald-500 dark:bg-emerald-400 shrink-0" />
          <span className="text-[10px] font-mono tracking-widest text-slate-600 dark:text-white/35 uppercase">
            access · {entries.length} lines
          </span>
        </div>
        <div
          className="flex-1 overflow-auto font-mono text-[11px] md:text-xs leading-relaxed px-1 py-2 text-slate-900 dark:text-slate-200"
          onScroll={onScroll}
        >
          {entries.length === 0 && !err && (
            <p className="text-slate-500 dark:text-white/25 px-3 py-8 text-center">
              아직 기록된 요청이 없습니다.
            </p>
          )}
          <ul className="space-y-0.5 px-2">
            {entries.map((e) => (
              <li
                key={e.id}
                className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 rounded px-1.5 py-0.5 hover:bg-slate-200/80 border border-transparent hover:border-slate-300 dark:hover:bg-white/[0.04] dark:hover:border-white/5"
              >
                <span className="text-slate-700 dark:text-white/35 shrink-0 w-[190px] tabular-nums">
                  {e.ts.replace("T", " ").replace("Z", " UTC")}
                </span>
                <span className={`shrink-0 w-14 font-semibold ${methodTone(e.method)}`}>{e.method}</span>
                <span className={`shrink-0 w-10 tabular-nums text-right ${statusTone(e.status)}`}>{e.status}</span>
                <span className="text-slate-800 dark:text-white/50 tabular-nums shrink-0 w-16 text-right">
                  {e.latency_ms < 10 ? e.latency_ms.toFixed(2) : e.latency_ms.toFixed(0)}ms
                </span>
                <span className="text-slate-900 dark:text-white/70 break-all min-w-0 flex-1 font-medium">
                  {e.path}
                </span>
              </li>
            ))}
          </ul>
          <div ref={bottomRef} />
        </div>
      </div>
    </div>
  );
}
