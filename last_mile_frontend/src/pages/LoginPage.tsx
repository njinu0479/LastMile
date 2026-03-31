// src/pages/LoginPage.tsx
// Last Mile — 로그인 / 회원가입 페이지

import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAuth } from "../App";
import { authAPI, type UserType } from "../api/client";

type Tab = "login" | "signup";
type Step = "idle" | "loading" | "error";

const USER_TYPE_OPTIONS: { value: UserType; label: string; desc: string; emoji: string }[] = [
  { value: "standard",   label: "일반",   desc: "기본 보행자",       emoji: "🚶" },
  { value: "wheelchair", label: "휠체어", desc: "장벽 없는 경로 우선", emoji: "♿" },
  { value: "stroller",   label: "유모차", desc: "평탄한 경로 우선",   emoji: "🍼" },
];

export default function LoginPage() {
  const { login } = useAuth();
  const navigate = useNavigate();

  const [tab, setTab] = useState<Tab>("login");
  const [step, setStep] = useState<Step>("idle");
  const [error, setError] = useState("");

  const [email, setEmail]       = useState("");
  const [password, setPassword] = useState("");
  const [userType, setUserType] = useState<UserType>("standard");

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setStep("loading");
    setError("");
    try {
      const { data } = await authAPI.login(email, password);
      await login(data.access_token, data.refresh_token);
      navigate("/welcome");
    } catch (err: unknown) {
      const msg =
        (err as { response?: { data?: { error?: string } } })?.response?.data
          ?.error ?? "로그인에 실패했습니다";
      setError(msg);
      setStep("error");
    }
  };

  const handleSignup = async (e: React.FormEvent) => {
    e.preventDefault();
    setStep("loading");
    setError("");
    try {
      const { data } = await authAPI.signup(email, password, userType);
      await login(data.tokens.access_token, data.tokens.refresh_token);
      navigate("/welcome");
    } catch (err: unknown) {
      const msg =
        (err as { response?: { data?: { error?: string } } })?.response?.data
          ?.error ?? "회원가입에 실패했습니다";
      setError(msg);
      setStep("error");
    }
  };

  return (
    <div className="min-h-screen bg-[#0a0f1e] flex items-center justify-center p-4 font-['IBM_Plex_Mono',monospace] relative overflow-hidden">

      {/* 배경 그리드 */}
      <div
        className="absolute inset-0 opacity-[0.03]"
        style={{
          backgroundImage:
            "linear-gradient(#4ade80 1px, transparent 1px), linear-gradient(90deg, #4ade80 1px, transparent 1px)",
          backgroundSize: "40px 40px",
        }}
      />

      {/* 배경 글로우 블롭 */}
      <div className="absolute -top-32 -left-32 w-96 h-96 rounded-full bg-[#4ade80]/[0.06] blur-[100px] pointer-events-none" />
      <div className="absolute -bottom-32 -right-24 w-80 h-80 rounded-full bg-[#4ade80]/[0.05] blur-[120px] pointer-events-none" />
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[500px] h-64 rounded-full bg-[#4ade80]/[0.03] blur-[80px] pointer-events-none" />

      <div className="relative w-full max-w-md">

        {/* 헤더 */}
        <div className="mb-8 text-center">
          {/* 아이콘 타일 */}
          <div className="inline-flex items-center justify-center mb-5">
            <div className="relative">
              <div className="absolute inset-0 rounded-xl bg-[#4ade80]/20 blur-xl animate-pulse" />
              <div className="relative w-14 h-14 rounded-xl border border-[#4ade80]/30 bg-[#4ade80]/10 flex items-center justify-center shadow-[0_0_30px_rgba(74,222,128,0.15)]">
                <span className="text-[#4ade80] text-2xl">◈</span>
              </div>
            </div>
          </div>
          <h1 className="text-white text-xl tracking-[0.35em] font-bold mb-1.5">
            LAST MILE
          </h1>
          <p className="text-white/25 text-xs tracking-[0.2em]">
            나를 위한 보행 경로
          </p>
        </div>

        {/* 카드 */}
        <div className="
          bg-white/[0.03] backdrop-blur-sm rounded-2xl p-8
          border border-white/[0.08]
          border-t-[#4ade80]/[0.12]
          shadow-[0_0_60px_rgba(74,222,128,0.04),0_20px_60px_rgba(0,0,0,0.4)]
        ">
          {/* 탭 */}
          <div className="relative flex mb-8 bg-white/[0.05] rounded-xl p-1">
            {/* 슬라이딩 인디케이터 */}
            <div
              className="absolute top-1 bottom-1 w-[calc(50%-4px)] bg-[#4ade80] rounded-lg transition-transform duration-300 ease-[cubic-bezier(0.34,1.56,0.64,1)] shadow-[0_0_20px_rgba(74,222,128,0.3)]"
              style={{ transform: tab === "login" ? "translateX(0)" : "translateX(calc(100% + 8px))" }}
            />
            {(["login", "signup"] as Tab[]).map((t) => (
              <button
                key={t}
                onClick={() => { setTab(t); setError(""); }}
                className={`relative flex-1 py-2.5 text-xs tracking-widest rounded-lg transition-colors duration-300 font-bold z-10 ${
                  tab === t ? "text-[#0a0f1e]" : "text-white/35 hover:text-white/60"
                }`}
              >
                {t === "login" ? "로그인" : "회원가입"}
              </button>
            ))}
          </div>

          {/* 로그인 폼 */}
          {tab === "login" && (
            <form onSubmit={handleLogin} className="flex flex-col gap-4">
              <Field label="이메일"   type="email"    value={email}    onChange={setEmail}    placeholder="name@example.com" icon="@" />
              <Field label="비밀번호" type="password" value={password} onChange={setPassword} placeholder="••••••••"           icon="⌑" />
              {error && <ErrorMsg msg={error} />}
              <SubmitBtn loading={step === "loading"} label="로그인" />
            </form>
          )}

          {/* 회원가입 폼 */}
          {tab === "signup" && (
            <form onSubmit={handleSignup} className="flex flex-col gap-4">
              <Field label="이메일"   type="email"    value={email}    onChange={setEmail}    placeholder="name@example.com"              icon="@" />
              <Field label="비밀번호" type="password" value={password} onChange={setPassword} placeholder="대/소문자 + 숫자 + 특수문자 8자 이상" icon="⌑" />

              {/* 보행 유형 */}
              <div>
                <label className="block text-white/35 text-xs tracking-widest mb-3">
                  보행 유형
                </label>
                <div className="grid grid-cols-3 gap-2">
                  {USER_TYPE_OPTIONS.map(({ value, label, desc, emoji }) => (
                    <button
                      key={value}
                      type="button"
                      onClick={() => setUserType(value)}
                      className={`relative p-3.5 rounded-xl border text-center transition-all duration-200 overflow-hidden ${
                        userType === value
                          ? "border-[#4ade80]/60 bg-gradient-to-b from-[#4ade80]/15 to-[#4ade80]/5 text-[#4ade80] shadow-[0_0_20px_rgba(74,222,128,0.12)]"
                          : "border-white/[0.08] bg-white/[0.02] text-white/30 hover:border-white/20 hover:text-white/50 hover:bg-white/[0.04]"
                      }`}
                    >
                      {userType === value && (
                        <div className="absolute top-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-[#4ade80]/50 to-transparent" />
                      )}
                      <div className="text-xl mb-1.5">{emoji}</div>
                      <div className="text-xs font-bold mb-0.5 tracking-wider">{label}</div>
                      <div className="text-[10px] opacity-50 leading-tight">{desc}</div>
                    </button>
                  ))}
                </div>
              </div>

              {error && <ErrorMsg msg={error} />}
              <SubmitBtn loading={step === "loading"} label="가입하기" />
            </form>
          )}
        </div>

        {/* 하단 푸터 */}
        <p className="text-center text-white/10 text-[10px] tracking-widest mt-6">
          v1.0 · LAST MILE · All rights reserved
        </p>
      </div>
    </div>
  );
}

// ── 공통 서브 컴포넌트 ──────────────────────────────────────────

function Field({
  label, type, value, onChange, placeholder, icon,
}: {
  label: string;
  type: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  icon?: string;
}) {
  return (
    <div className="group">
      <label className="block text-white/35 text-xs tracking-widest mb-2 group-focus-within:text-[#4ade80]/70 transition-colors duration-200">
        {label}
      </label>
      <div className="relative">
        {icon && (
          <span className="absolute left-3.5 top-1/2 -translate-y-1/2 text-white/20 text-sm group-focus-within:text-[#4ade80]/50 transition-colors duration-200 select-none">
            {icon}
          </span>
        )}
        <input
          type={type}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          required
          className="
            w-full bg-white/[0.04] border border-white/[0.08] rounded-xl
            pl-10 pr-4 py-3 text-white text-sm placeholder-white/15
            focus:outline-none
            focus:border-l-2 focus:border-l-[#4ade80]/60
            focus:border-[#4ade80]/30
            focus:ring-1 focus:ring-[#4ade80]/10
            focus:bg-white/[0.06]
            transition-all duration-200
          "
        />
      </div>
    </div>
  );
}

function ErrorMsg({ msg }: { msg: string }) {
  return (
    <div className="flex items-start gap-2 text-red-400/80 text-xs tracking-wide border border-red-500/20 bg-red-500/[0.06] rounded-xl px-3.5 py-2.5">
      <span className="flex-shrink-0 mt-px">⚠</span>
      <span>{msg}</span>
    </div>
  );
}

function SubmitBtn({ loading, label }: { loading: boolean; label: string }) {
  return (
    <button
      type="submit"
      disabled={loading}
      className="
        group mt-2 w-full
        bg-gradient-to-r from-[#4ade80] to-[#22c55e]
        text-[#0a0f1e] font-bold text-sm tracking-widest
        py-3.5 rounded-xl
        hover:from-[#86efac] hover:to-[#4ade80]
        hover:shadow-[0_0_30px_rgba(74,222,128,0.25)]
        active:scale-[0.98]
        transition-all duration-200
        disabled:opacity-40 disabled:cursor-not-allowed
        flex items-center justify-center gap-2
        relative overflow-hidden
      "
    >
      {/* 호버 시 shimmer 효과 */}
      <div className="absolute inset-0 bg-gradient-to-r from-transparent via-white/10 to-transparent -translate-x-full group-hover:translate-x-full transition-transform duration-700 ease-in-out" />

      {loading ? (
        <>
          <span className="w-4 h-4 border-2 border-[#0a0f1e]/30 border-t-[#0a0f1e] rounded-full animate-spin" />
          <span>처리 중...</span>
        </>
      ) : (
        <>
          <span>{label}</span>
          <span className="translate-x-0 group-hover:translate-x-1 transition-transform duration-200">→</span>
        </>
      )}
    </button>
  );
}