// src/pages/ProfilePage.tsx
// Last Mile — 내 정보 페이지
//
// 기능:
//   - 프로필 정보 확인 (이메일, 유형, 역할)
//   - user_type 변경 (standard / wheelchair / stroller)
//   - 가중치 설정 변경 (0~3)
//   - 회원 탈퇴 (확인 모달)

import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAuth } from "../App";
import { authAPI, type UserType } from "../api/client";

type Tab = "profile" | "preferences" | "account";

const USER_TYPE_OPTIONS: { value: UserType; label: string; icon: string; desc: string }[] = [
  { value: "standard",   label: "일반",   icon: "◎", desc: "기본 보행자" },
  { value: "wheelchair", label: "휠체어", icon: "◉", desc: "배리어 프리 경로" },
  { value: "stroller",   label: "유모차", icon: "◈", desc: "평탄한 경로 우선" },
];

const PREF_CONFIGS = [
  { key: "stair_avoidance",  label: "계단 회피",   icon: "⊟" },
  { key: "slope_avoidance",  label: "오르막 회피", icon: "⊿" },
  { key: "safety_priority",  label: "안심 경로",   icon: "◉" },
  { key: "main_road_prefer", label: "대로 우선",   icon: "◎" },
];

const LEVEL_LABELS = ["OFF", "하", "중", "상"];

export default function ProfilePage() {
  const { user, preferences, logout, refreshProfile } = useAuth();
  const navigate = useNavigate();

  const [tab, setTab] = useState<Tab>("profile");
  const [saving, setSaving] = useState(false);
  const [saveMsg, setSaveMsg] = useState<{ type: "ok" | "err"; text: string } | null>(null);
  const [showDeleteModal, setShowDeleteModal] = useState(false);
  const [deleteConfirm, setDeleteConfirm] = useState("");
  const [deleting, setDeleting] = useState(false);

  // 로컬 편집 상태
  const [localPrefs, setLocalPrefs] = useState({
    stair_avoidance:  preferences?.stair_avoidance  ?? 0,
    slope_avoidance:  preferences?.slope_avoidance  ?? 0,
    safety_priority:  preferences?.safety_priority  ?? 0,
    main_road_prefer: preferences?.main_road_prefer ?? 0,
  });

  // ── 가중치 저장 ───────────────────────────────────────────────
  const handleSavePrefs = async () => {
    setSaving(true);
    setSaveMsg(null);
    try {
      await authAPI.updatePreferences(localPrefs);
      await refreshProfile();
      setSaveMsg({ type: "ok", text: "설정이 저장되었습니다" });
    } catch {
      setSaveMsg({ type: "err", text: "저장에 실패했습니다" });
    } finally {
      setSaving(false);
    }
  };

  // ── 회원 탈퇴 ─────────────────────────────────────────────────
  const handleDelete = async () => {
    if (deleteConfirm !== "탈퇴합니다") return;
    setDeleting(true);
    try {
      await authAPI.deleteMe();
      logout();
      navigate("/login");
    } catch {
      setSaveMsg({ type: "err", text: "탈퇴 처리에 실패했습니다" });
      setDeleting(false);
      setShowDeleteModal(false);
    }
  };

  return (
    <div className="min-h-full bg-[#0a0f1e] text-white font-['IBM_Plex_Mono',monospace] p-6 md:p-10 max-w-2xl mx-auto">
      {/* 헤더 */}
      <div className="mb-8">
        <p className="text-white/30 text-xs tracking-[0.3em] mb-1">내 정보</p>
        <h1 className="text-white text-xl font-bold">{user?.email}</h1>
        <div className="flex items-center gap-2 mt-1">
          <span className="text-white/30 text-xs">
            {USER_TYPE_OPTIONS.find((t) => t.value === user?.user_type)?.label ?? user?.user_type}
          </span>
          {user?.role === "admin" && (
            <span className="text-[10px] text-[#fbbf24] border border-[#fbbf24]/30 px-2 py-0.5 rounded">
              ADMIN
            </span>
          )}
        </div>
      </div>

      {/* 탭 */}
      <div className="flex gap-1 mb-8 bg-white/5 rounded-lg p-1 w-fit">
        {(
          [
            { key: "profile",     label: "프로필" },
            { key: "preferences", label: "경로 설정" },
            { key: "account",     label: "계정 관리" },
          ] as { key: Tab; label: string }[]
        ).map(({ key, label }) => (
          <button
            key={key}
            onClick={() => { setTab(key); setSaveMsg(null); }}
            className={`px-4 py-2 text-xs tracking-widest rounded-md transition-all ${
              tab === key
                ? "bg-[#4ade80] text-[#0a0f1e] font-bold"
                : "text-white/40 hover:text-white/70"
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {/* ── 프로필 탭 ── */}
      {tab === "profile" && (
        <div className="flex flex-col gap-4">
          <InfoRow label="이메일" value={user?.email ?? "-"} />
          <InfoRow label="가입일" value={user?.created_at ? new Date(user.created_at).toLocaleDateString("ko-KR") : "-"} />
          <InfoRow label="계정 유형" value={user?.role === "admin" ? "관리자" : "일반 사용자"} />

          {/* 보행 유형 변경 */}
          <div className="mt-4">
            <p className="text-white/30 text-xs tracking-widest mb-3">보행 유형</p>
            <div className="grid grid-cols-3 gap-3">
              {USER_TYPE_OPTIONS.map(({ value, label, icon, desc }) => (
                <div
                  key={value}
                  className={`p-4 rounded-xl border text-center ${
                    user?.user_type === value
                      ? "border-[#4ade80]/50 bg-[#4ade80]/5"
                      : "border-white/5 bg-white/[0.02]"
                  }`}
                >
                  <div
                    className={`text-xl mb-2 ${
                      user?.user_type === value ? "text-[#4ade80]" : "text-white/20"
                    }`}
                  >
                    {icon}
                  </div>
                  <div className="text-xs font-bold mb-0.5">{label}</div>
                  <div className="text-[10px] text-white/30">{desc}</div>
                </div>
              ))}
            </div>
            <p className="text-white/20 text-[10px] mt-2">
              보행 유형 변경은 아직 지원되지 않습니다 (v2 예정)
            </p>
          </div>
        </div>
      )}

      {/* ── 경로 설정 탭 ── */}
      {tab === "preferences" && (
        <div className="flex flex-col gap-6">
          <p className="text-white/30 text-xs">
            기본 가중치를 설정하면 경로 찾기 시 자동으로 적용됩니다.
          </p>

          {PREF_CONFIGS.map(({ key, label, icon }) => (
            <div key={key}>
              <div className="flex items-center justify-between mb-3">
                <div className="flex items-center gap-2">
                  <span className="text-white/40 text-sm">{icon}</span>
                  <span className="text-white/80 text-sm">{label}</span>
                </div>
                <span
                  className={`text-sm font-bold ${
                    localPrefs[key as keyof typeof localPrefs] === 0
                      ? "text-white/20"
                      : "text-[#4ade80]"
                  }`}
                >
                  {LEVEL_LABELS[localPrefs[key as keyof typeof localPrefs]]}
                </span>
              </div>

              {/* 4단계 버튼 */}
              <div className="flex gap-2">
                {[0, 1, 2, 3].map((level) => (
                  <button
                    key={level}
                    onClick={() =>
                      setLocalPrefs((prev) => ({ ...prev, [key]: level }))
                    }
                    className={`flex-1 py-3 rounded-lg text-xs font-bold transition-all ${
                      localPrefs[key as keyof typeof localPrefs] === level
                        ? "bg-[#4ade80] text-[#0a0f1e]"
                        : "bg-white/5 text-white/30 hover:bg-white/10"
                    }`}
                  >
                    {LEVEL_LABELS[level]}
                  </button>
                ))}
              </div>
            </div>
          ))}

          {saveMsg && (
            <p
              className={`text-xs border rounded-lg px-3 py-2 ${
                saveMsg.type === "ok"
                  ? "text-[#4ade80]/80 border-[#4ade80]/20 bg-[#4ade80]/5"
                  : "text-red-400/80 border-red-500/20 bg-red-500/5"
              }`}
            >
              {saveMsg.text}
            </p>
          )}

          <button
            onClick={handleSavePrefs}
            disabled={saving}
            className="w-full bg-[#4ade80] text-[#0a0f1e] font-bold text-xs tracking-widest py-3 rounded-lg hover:bg-[#86efac] active:scale-[0.98] transition-all disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {saving ? "저장 중..." : "설정 저장 →"}
          </button>
        </div>
      )}

      {/* ── 계정 관리 탭 ── */}
      {tab === "account" && (
        <div className="flex flex-col gap-4">
          <div className="border border-red-500/10 rounded-xl p-6 bg-red-500/[0.02]">
            <h3 className="text-red-400 text-sm font-bold mb-2">회원 탈퇴</h3>
            <p className="text-white/30 text-xs leading-relaxed mb-4">
              탈퇴 시 이메일 등 개인정보는 즉시 익명화되며 복구할 수 없습니다.
              로그인 토큰도 모두 파기됩니다.
            </p>
            <button
              onClick={() => setShowDeleteModal(true)}
              className="px-4 py-2 text-xs text-red-400 border border-red-500/20 rounded-lg hover:bg-red-500/10 transition-all"
            >
              탈퇴 진행 →
            </button>
          </div>
        </div>
      )}

      {/* ── 탈퇴 확인 모달 ── */}
      {showDeleteModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 backdrop-blur-sm px-4">
          <div className="w-full max-w-sm bg-[#111827] border border-red-500/20 rounded-2xl p-6">
            <h3 className="text-red-400 text-sm font-bold mb-2">정말 탈퇴하시겠습니까?</h3>
            <p className="text-white/30 text-xs mb-4 leading-relaxed">
              이 작업은 되돌릴 수 없습니다. 확인하려면 아래에{" "}
              <span className="text-white/60 font-bold">탈퇴합니다</span>를 입력해주세요.
            </p>
            <input
              type="text"
              value={deleteConfirm}
              onChange={(e) => setDeleteConfirm(e.target.value)}
              placeholder="탈퇴합니다"
              className="w-full bg-white/5 border border-white/10 rounded-lg px-4 py-3 text-white text-xs placeholder-white/20 focus:outline-none focus:border-red-500/30 mb-4"
            />
            <div className="flex gap-3">
              <button
                onClick={() => { setShowDeleteModal(false); setDeleteConfirm(""); }}
                className="flex-1 py-2.5 text-xs text-white/40 border border-white/10 rounded-lg hover:border-white/20 transition-all"
              >
                취소
              </button>
              <button
                onClick={handleDelete}
                disabled={deleteConfirm !== "탈퇴합니다" || deleting}
                className="flex-1 py-2.5 text-xs font-bold text-red-400 border border-red-500/30 rounded-lg hover:bg-red-500/10 transition-all disabled:opacity-30 disabled:cursor-not-allowed"
              >
                {deleting ? "처리 중..." : "탈퇴 확인"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

// ── 헬퍼 컴포넌트 ─────────────────────────────────────────────

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between py-3 border-b border-white/5">
      <span className="text-white/30 text-xs tracking-widest">{label}</span>
      <span className="text-white/70 text-xs">{value}</span>
    </div>
  );
}