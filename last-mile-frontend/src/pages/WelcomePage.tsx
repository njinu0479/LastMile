// src/pages/WelcomePage.tsx
// Last Mile — 앱 소개 페이지 (로그인 후 첫 화면)

import { useNavigate } from "react-router-dom";
import { useAuth } from "../auth/AuthContext";
import { Button } from "../components/ui/button";
import { Card, CardContent } from "../components/ui/card";

const FEATURES = [
  {
    icon: "◎",
    title: "맞춤 경로 설계",
    desc: "계단·오르막·야간 안심 등 7가지 요소를 0∼3단계로 조합. 단순 최단 거리가 아닌 당신의 상황에 맞는 길을 찾아냅니다.",
    color: "#4ade80",
  },
  {
    icon: "◈",
    title: "공원·광장 횡단",
    desc: "기존 지도가 선(Line)으로만 취급하던 공원을 면(Polygon)으로 처리. 출입구 간 실제 최단 가시 거리를 경로에 통합합니다.",
    color: "#60a5fa",
  },
  {
    icon: "◉",
    title: "지름길 제보",
    desc: "지도에 없는 쪽문, 지하도 출입구를 직접 제보하세요. 관리자 승인 후 모든 사용자의 경로에 반영됩니다.",
    color: "#f472b6",
  },
  {
    icon: "◇",
    title: "동적 비용 함수",
    desc: "Total Cost = Distance × (1 + Σ Feature_Penalty × Intensity). 당신의 선택이 곧 가중치가 됩니다.",
    color: "#fbbf24",
  },
];

const STATS = [
  { label: "경로 유형", value: "3종" },
  { label: "회피 요소", value: "4가지" },
  { label: "안전 데이터", value: "공공DB" },
  { label: "실시간 반영", value: "즉시" },
];

export default function WelcomePage() {
  const { user } = useAuth();
  const navigate = useNavigate();

  return (
    <div className="min-h-full bg-[hsl(var(--background))] text-[hsl(var(--foreground))]">
      <div className="max-w-4xl mx-auto px-6 md:px-8">
        {/* ── 히어로 섹션 ── */}
        <section className="relative pt-14 pb-16">
          {/* 배경 글로우 */}
          <div className="absolute top-0 right-0 w-96 h-96 rounded-full bg-[#4ade80]/[0.04] blur-[100px] pointer-events-none" />

          <div className="relative">
            {/* 유저 인사 배지 */}
            {user && (
              <div className="inline-flex items-center gap-2 mb-8">
                <span className="flex items-center gap-2 bg-[#4ade80]/10 border border-[#4ade80]/20 text-[#4ade80] rounded-full px-4 py-1.5 text-xs tracking-widest">
                  <span className="w-1.5 h-1.5 rounded-full bg-[#4ade80] animate-pulse" />
                  {user.email}
                  {user.role === "admin" && (
                    <span className="ml-1 bg-[#fbbf24]/15 border border-[#fbbf24]/25 text-[#fbbf24] rounded-full px-2 py-0.5 text-[10px] tracking-widest">
                      ADMIN
                    </span>
                  )}
                </span>
              </div>
            )}

            {/* 메인 타이틀 */}
            <h1 className="text-4xl md:text-6xl font-bold leading-[1.15] tracking-tight mb-6">
              단순한 최단 거리가
              <br />
              <span className="text-[#4ade80] relative">
                아닌 경로
                <span className="absolute -bottom-1 left-0 w-full h-px bg-gradient-to-r from-[#4ade80]/60 to-transparent" />
              </span>
            </h1>

            {/* 서브타이틀 */}
            <p className="text-slate-600 dark:text-white/35 text-sm md:text-base leading-relaxed max-w-lg mb-10">
              계단을 피하고 싶은 날, 가로등이 많은 길을 원하는 밤, 공원을 가로질러 가고 싶은 아침 —
              Last Mile은 당신의 상황을 이해합니다.
            </p>

            {/* CTA 버튼 */}
            <Button
              onClick={() => navigate("/route")}
              className="group relative inline-flex items-center gap-3 px-8 py-6 rounded-xl overflow-hidden tracking-widest hover:shadow-[0_0_40px_rgba(74,222,128,0.22)]"
            >
              {/* shimmer */}
              <div className="absolute inset-0 bg-gradient-to-r from-transparent via-white/15 to-transparent -translate-x-full group-hover:translate-x-full transition-transform duration-700" />
              <span>경로 찾기 시작</span>
              <span className="group-hover:translate-x-1 transition-transform duration-200">→</span>
            </Button>
          </div>
        </section>

        {/* ── 통계 섹션 ── */}
        <section className="pb-16">
          <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
            {STATS.map(({ label, value }) => (
              <Card
                key={label}
                className="border-t-[#4ade80]/20 hover:bg-slate-50 dark:hover:bg-white/[0.04] transition-all duration-200"
              >
                <CardContent className="p-5 text-center">
                  <div className="text-2xl font-bold text-[#4ade80] mb-1.5">{value}</div>
                  <div className="text-slate-500 dark:text-white/30 text-xs tracking-widest">{label}</div>
                </CardContent>
              </Card>
            ))}
          </div>
        </section>

        {/* ── 기능 카드 섹션 ── */}
        <section className="pb-16">
          <p className="text-slate-400 dark:text-white/25 text-xs tracking-[0.3em] mb-6">주요 기능</p>
          <div className="grid md:grid-cols-2 gap-3">
            {FEATURES.map(({ icon, title, desc, color }) => (
              <div
                key={title}
                className="
                  group relative rounded-2xl border border-slate-200/90
                  bg-white/70 p-6 overflow-hidden
                  hover:-translate-y-0.5 hover:border-slate-300 hover:bg-white
                  hover:shadow-[0_8px_32px_rgba(15,23,42,0.08)]
                  dark:border-white/[0.06] dark:bg-white/[0.02]
                  dark:hover:border-white/[0.12] dark:hover:bg-white/[0.04]
                  dark:hover:shadow-[0_8px_32px_rgba(0,0,0,0.3)]
                  transition-all duration-200 cursor-default
                "
              >
                {/* 왼쪽 액센트 바 */}
                <div
                  className="absolute left-0 top-6 bottom-6 w-0.5 rounded-full opacity-0 group-hover:opacity-100 transition-opacity duration-200"
                  style={{ backgroundColor: color }}
                />

                {/* 아이콘 타일 */}
                <div
                  className="w-10 h-10 rounded-lg flex items-center justify-center text-lg mb-4 transition-transform duration-200 group-hover:scale-110"
                  style={{ backgroundColor: `${color}15`, color }}
                >
                  {icon}
                </div>

                <h3 className="text-slate-900 dark:text-white text-sm font-bold tracking-wide mb-2">{title}</h3>
                <p className="text-slate-600 dark:text-white/30 text-xs leading-relaxed">{desc}</p>
              </div>
            ))}
          </div>
        </section>

        {/* ── 알고리즘 섹션 ── */}
        <section className="pb-16">
          <div className="relative rounded-2xl border border-slate-200/90 bg-slate-50 dark:border-white/[0.06] dark:bg-[#060a14] p-8 overflow-hidden">
            {/* 배경 장식 */}
            <div className="absolute top-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-[#4ade80]/20 to-transparent" />
            <div className="absolute -right-16 -bottom-16 w-48 h-48 rounded-full bg-[#4ade80]/[0.03] blur-2xl pointer-events-none" />

            {/* 라벨 */}
            <span className="inline-flex items-center gap-1.5 bg-slate-100 border border-slate-200 rounded-full px-3 py-1 text-[10px] text-slate-500 tracking-widest mb-6 dark:bg-white/5 dark:border-white/10 dark:text-white/30">
              <span className="w-1 h-1 rounded-full bg-[#4ade80]/50" />
              알고리즘
            </span>

            {/* 수식 */}
            <div className="font-mono text-center py-4">
              <div className="flex flex-wrap items-center justify-center gap-x-3 gap-y-2 text-sm md:text-base">
                <span className="text-[#4ade80] font-bold">Total_Cost</span>
                <span className="text-slate-400 dark:text-white/30">=</span>
                <span className="text-slate-700 dark:text-white/60">Distance</span>
                <span className="text-slate-400 dark:text-white/30">×</span>
                <span className="text-slate-700 dark:text-white/60">(1 + Σ</span>
                <span className="text-[#60a5fa]">Feature_Penalty</span>
                <span className="text-slate-400 dark:text-white/30">×</span>
                <span className="text-[#f472b6]">Intensity</span>
                <span className="text-slate-700 dark:text-white/60">)</span>
              </div>
            </div>

            <p className="text-slate-500 dark:text-white/20 text-xs text-center mt-4 leading-relaxed">
              선택한 회피 강도가 높을수록 해당 간선의 비용이 최대 5배까지 상승합니다
            </p>
          </div>
        </section>
      </div>
    </div>
  );
}
