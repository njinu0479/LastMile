// src/components/Layout.tsx
import { NavLink, Outlet, useNavigate, useLocation } from "react-router-dom";
import { useAuth } from "../auth/AuthContext";
import { Button } from "./ui/button";
import { Separator } from "./ui/separator";

const NAV = [
  { to: "/welcome",  icon: "◈", label: "홈" },
  { to: "/route",    icon: "◎", label: "경로 찾기" },
  { to: "/gateways", icon: "◉", label: "지름길" },
  { to: "/profile",  icon: "◇", label: "내 정보" },
];

// 이메일 → 이니셜 추출
function getInitials(email?: string) {
  if (!email) return "?";
  return email[0].toUpperCase();
}

// 현재 경로 → 페이지 타이틀
function getPageTitle(pathname: string) {
  if (pathname === "/admin/gateways") return "승인 대시보드";
  if (pathname === "/admin/safety-map") return "안전 데이터 지도";
  if (pathname === "/admin/graph-map") return "반영 그래프 지도";
  if (pathname === "/admin/system") return "서버 리소스";
  if (pathname === "/admin/logs") return "액세스 로그";
  return NAV.find((n) => n.to === pathname)?.label ?? "";
}

export default function Layout() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  const handleLogout = () => {
    logout();
    navigate("/login");
  };

  return (
    <div className="min-h-screen bg-[hsl(var(--background))] flex">

      {/* ── 사이드바 (데스크톱) ── */}
      <aside className="
        hidden md:flex
        w-60 flex-shrink-0 flex-col
        bg-gradient-to-b from-[#080c18] to-[#060a14]
        border-r border-white/10
        relative
      ">
        {/* 사이드바 상단 글로우 */}
        <div className="absolute top-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-[#4ade80]/30 to-transparent" />

        {/* 로고 영역 */}
        <div className="h-16 flex items-center px-5 border-b border-white/10 gap-3">
          <div className="relative flex items-center justify-center w-7 h-7">
            <div className="absolute inset-0 rounded-md bg-[#4ade80]/10 blur-sm" />
            <span className="relative text-[#4ade80] text-lg">◈</span>
          </div>
          <div className="flex items-center gap-2">
            <span className="text-[#4ade80] font-bold tracking-[0.25em] text-sm">
              LAST MILE
            </span>
            {/* 라이브 펄스 점 */}
            <span className="relative flex h-1.5 w-1.5">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-[#4ade80] opacity-60" />
              <span className="relative inline-flex rounded-full h-1.5 w-1.5 bg-[#4ade80]" />
            </span>
          </div>
        </div>

        {/* 네비게이션 */}
        <nav className="flex-1 py-5 flex flex-col gap-0.5 px-3">
          {NAV.map(({ to, icon, label }) => (
            <NavLink
              key={to}
              to={to}
              className={({ isActive }) =>
                `group relative flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-all duration-200 ${
                  isActive
                    ? "bg-[#4ade80]/10 text-[#4ade80]"
                    : "text-white/30 hover:text-white/70 hover:bg-white/[0.04]"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {/* 액티브 왼쪽 강조 바 */}
                  {isActive && (
                    <span className="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-5 bg-[#4ade80] rounded-full shadow-[0_0_8px_#4ade80]" />
                  )}
                  <span className={`text-base w-5 text-center flex-shrink-0 transition-transform duration-200 ${isActive ? "scale-110" : "group-hover:scale-105"}`}>
                    {icon}
                  </span>
                  <span className="tracking-wider">{label}</span>
                  {/* 액티브 우측 글로우 */}
                  {isActive && (
                    <span className="ml-auto w-1 h-1 rounded-full bg-[#4ade80]/70" />
                  )}
                </>
              )}
            </NavLink>
          ))}

          {user?.role === "admin" && (
            <>
            <NavLink
              to="/admin/gateways"
              className={({ isActive }) =>
                `group relative flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-all duration-200 mt-2 ${
                  isActive
                    ? "bg-[#fbbf24]/10 text-[#fbbf24]"
                    : "text-white/30 hover:text-white/70 hover:bg-white/[0.04]"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && (
                    <span className="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-5 bg-[#fbbf24] rounded-full shadow-[0_0_8px_#fbbf24]" />
                  )}
                  <span
                    className={`text-base w-5 text-center flex-shrink-0 transition-transform duration-200 ${
                      isActive ? "scale-110" : "group-hover:scale-105"
                    }`}
                  >
                    ⛨
                  </span>
                  <span className="tracking-wider">승인 대시보드</span>
                  {isActive && <span className="ml-auto w-1 h-1 rounded-full bg-[#fbbf24]/70" />}
                </>
              )}
            </NavLink>
            <NavLink
              to="/admin/safety-map"
              className={({ isActive }) =>
                `group relative flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-all duration-200 ${
                  isActive
                    ? "bg-[#38bdf8]/10 text-[#38bdf8]"
                    : "text-white/30 hover:text-white/70 hover:bg-white/[0.04]"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && (
                    <span className="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-5 bg-[#38bdf8] rounded-full shadow-[0_0_8px_#38bdf8]" />
                  )}
                  <span
                    className={`text-base w-5 text-center flex-shrink-0 transition-transform duration-200 ${
                      isActive ? "scale-110" : "group-hover:scale-105"
                    }`}
                  >
                    ▣
                  </span>
                  <span className="tracking-wider">안전 데이터 지도</span>
                  {isActive && <span className="ml-auto w-1 h-1 rounded-full bg-[#38bdf8]/70" />}
                </>
              )}
            </NavLink>
            <NavLink
              to="/admin/graph-map"
              className={({ isActive }) =>
                `group relative flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-all duration-200 ${
                  isActive
                    ? "bg-[#a78bfa]/10 text-[#a78bfa]"
                    : "text-white/30 hover:text-white/70 hover:bg-white/[0.04]"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && (
                    <span className="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-5 bg-[#a78bfa] rounded-full shadow-[0_0_8px_#a78bfa]" />
                  )}
                  <span
                    className={`text-base w-5 text-center flex-shrink-0 transition-transform duration-200 ${
                      isActive ? "scale-110" : "group-hover:scale-105"
                    }`}
                  >
                    ▦
                  </span>
                  <span className="tracking-wider">반영 그래프</span>
                  {isActive && <span className="ml-auto w-1 h-1 rounded-full bg-[#a78bfa]/70" />}
                </>
              )}
            </NavLink>
            <NavLink
              to="/admin/system"
              className={({ isActive }) =>
                `group relative flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-all duration-200 ${
                  isActive
                    ? "bg-[#94a3b8]/10 text-[#94a3b8]"
                    : "text-white/30 hover:text-white/70 hover:bg-white/[0.04]"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && (
                    <span className="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-5 bg-[#94a3b8] rounded-full shadow-[0_0_8px_#94a3b8]" />
                  )}
                  <span
                    className={`text-base w-5 text-center flex-shrink-0 transition-transform duration-200 ${
                      isActive ? "scale-110" : "group-hover:scale-105"
                    }`}
                  >
                    ⧉
                  </span>
                  <span className="tracking-wider">서버 리소스</span>
                  {isActive && <span className="ml-auto w-1 h-1 rounded-full bg-[#94a3b8]/70" />}
                </>
              )}
            </NavLink>
            <NavLink
              to="/admin/logs"
              className={({ isActive }) =>
                `group relative flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm transition-all duration-200 ${
                  isActive
                    ? "bg-[#f472b6]/10 text-[#f472b6]"
                    : "text-white/30 hover:text-white/70 hover:bg-white/[0.04]"
                }`
              }
            >
              {({ isActive }) => (
                <>
                  {isActive && (
                    <span className="absolute left-0 top-1/2 -translate-y-1/2 w-0.5 h-5 bg-[#f472b6] rounded-full shadow-[0_0_8px_#f472b6]" />
                  )}
                  <span
                    className={`text-base w-5 text-center flex-shrink-0 transition-transform duration-200 ${
                      isActive ? "scale-110" : "group-hover:scale-105"
                    }`}
                  >
                    ≡
                  </span>
                  <span className="tracking-wider">액세스 로그</span>
                  {isActive && <span className="ml-auto w-1 h-1 rounded-full bg-[#f472b6]/70" />}
                </>
              )}
            </NavLink>
            </>
          )}
        </nav>

        {/* 하단 유저 영역 */}
        <div className="p-3 border-t border-white/10">
          {/* 유저 정보 */}
          <div className="flex items-center gap-3 px-3 py-2.5 mb-1 rounded-lg bg-white/[0.02]">
            {/* 아바타 */}
            <div className="relative flex-shrink-0">
              <div className="w-7 h-7 rounded-full bg-[#4ade80]/15 border border-[#4ade80]/25 flex items-center justify-center">
                <span className="text-[#4ade80] text-xs font-bold">
                  {getInitials(user?.email)}
                </span>
              </div>
              <span className="absolute -bottom-0.5 -right-0.5 w-2 h-2 rounded-full bg-[#4ade80] border border-[#080c18]" />
            </div>
            <div className="flex-1 min-w-0">
              <p className="text-white/50 text-xs truncate">{user?.email}</p>
              {user?.role === "admin" && (
                <span className="inline-flex items-center px-1.5 py-0.5 rounded text-[9px] tracking-widest font-bold bg-[#fbbf24]/10 text-[#fbbf24] border border-[#fbbf24]/20">
                  ADMIN
                </span>
              )}
            </div>
          </div>

          <Separator className="my-2 bg-white/10" />
          <Button
            variant="ghost"
            className="w-full justify-start gap-3 text-white/25 hover:text-red-400 hover:bg-red-500/[0.07]"
            onClick={handleLogout}
          >
            <span className="text-base w-5 text-center">⊗</span>
            <span className="tracking-wider">로그아웃</span>
          </Button>
        </div>
      </aside>

      {/* ── 메인 콘텐츠 ── */}
      <div className="flex-1 flex flex-col min-w-0">

        {/* 상단 헤더 바 */}
        <header className="
          h-14 flex-shrink-0
          flex items-center justify-between
          px-6 border-b border-white/10
          bg-[#080c18]/60 backdrop-blur-sm
        ">
          <div className="flex items-center gap-2 text-xs text-white/25 tracking-widest">
            <span className="text-[#4ade80]/50">LAST MILE</span>
            <span>/</span>
            <span className="text-white/50">{getPageTitle(location.pathname)}</span>
          </div>
          {/* 모바일 로고 */}
          <span className="md:hidden text-[#4ade80] font-bold tracking-[0.2em] text-sm">LAST MILE</span>
          <div className="text-white/15 text-xs font-mono">
            {new Date().toLocaleTimeString("ko-KR", { hour: "2-digit", minute: "2-digit" })}
          </div>
        </header>

        {/* 페이지 콘텐츠 */}
        <main className="flex flex-1 flex-col overflow-auto relative min-h-0 pb-20 md:pb-0">
          {/* 배경 도트 패턴 */}
          <div
            className="absolute inset-0 pointer-events-none opacity-[0.025]"
            style={{
              backgroundImage: "radial-gradient(circle, #4ade80 1px, transparent 1px)",
              backgroundSize: "28px 28px",
            }}
          />
          <div className="relative z-10 flex w-full min-h-0 flex-1 flex-col">
            <Outlet />
          </div>
        </main>
      </div>

      {/* ── 하단 네비게이션 (모바일) ── */}
      <nav className="
        md:hidden fixed bottom-0 left-0 right-0 z-50
        bg-[#080c18]/95 backdrop-blur-md
        border-t border-white/10
        flex items-center justify-around
        px-2 pb-safe
      ">
        {NAV.map(({ to, icon, label }) => (
          <NavLink
            key={to}
            to={to}
            className={({ isActive }) =>
              `flex flex-col items-center gap-1 px-4 py-3 text-center transition-all duration-200 ${
                isActive ? "text-[#4ade80]" : "text-white/30"
              }`
            }
          >
            {({ isActive }) => (
              <>
                <span className={`text-lg transition-transform duration-200 ${isActive ? "scale-110" : ""}`}>
                  {icon}
                </span>
                <span className="text-[10px] tracking-wider">{label}</span>
                {isActive && (
                  <span className="w-1 h-1 rounded-full bg-[#4ade80] shadow-[0_0_6px_#4ade80]" />
                )}
              </>
            )}
          </NavLink>
        ))}
      </nav>

    </div>
  );
}