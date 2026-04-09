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
import { useAuth } from "../auth/AuthContext";
import { authAPI, type UserType } from "../api/client";
import { Button } from "../components/ui/button";
import { Card, CardContent } from "../components/ui/card";
import { Input } from "../components/ui/input";
import { Slider } from "../components/ui/slider";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../components/ui/tabs";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";

type Tab = "profile" | "preferences" | "account";

const USER_TYPE_OPTIONS: { value: UserType; label: string; icon: string; desc: string }[] = [
  { value: "standard", label: "일반", icon: "◎", desc: "기본 보행자" },
  { value: "wheelchair", label: "휠체어", icon: "◉", desc: "배리어 프리 경로" },
  { value: "stroller", label: "유모차", icon: "◈", desc: "평탄한 경로 우선" },
];

const PREF_CONFIGS = [
  { key: "stair_avoidance", label: "계단 회피", icon: "⊟" },
  { key: "slope_avoidance", label: "오르막 회피", icon: "⊿" },
  { key: "safety_priority", label: "안심 경로", icon: "◉" },
  { key: "main_road_prefer", label: "대로 우선", icon: "◎" },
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
    stair_avoidance: preferences?.stair_avoidance ?? 0,
    slope_avoidance: preferences?.slope_avoidance ?? 0,
    safety_priority: preferences?.safety_priority ?? 0,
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
    <div className="min-h-full bg-[hsl(var(--background))] text-[hsl(var(--foreground))] p-6 md:p-10 max-w-2xl mx-auto">
      {/* 헤더 */}
      <div className="mb-8">
        <p className="text-slate-500 dark:text-white/30 text-xs tracking-[0.3em] mb-1">내 정보</p>
        <h1 className="text-slate-900 dark:text-white text-xl font-bold">{user?.email}</h1>
        <div className="flex items-center gap-2 mt-1">
          <span className="text-slate-500 dark:text-white/30 text-xs">
            {USER_TYPE_OPTIONS.find((t) => t.value === user?.user_type)?.label ?? user?.user_type}
          </span>
          {user?.role === "admin" && (
            <span className="text-[10px] text-[#fbbf24] border border-[#fbbf24]/30 px-2 py-0.5 rounded">
              ADMIN
            </span>
          )}
        </div>
      </div>

      <Tabs
        value={tab}
        onValueChange={(v) => {
          setTab(v as Tab);
          setSaveMsg(null);
        }}
        className="mb-8"
      >
        <TabsList>
          <TabsTrigger value="profile">프로필</TabsTrigger>
          <TabsTrigger value="preferences">경로 설정</TabsTrigger>
          <TabsTrigger value="account">계정 관리</TabsTrigger>
        </TabsList>

        <TabsContent value="profile">
          <Card>
            <CardContent className="p-6">
              <div className="flex flex-col gap-4">
                <InfoRow label="이메일" value={user?.email ?? "-"} />
                <InfoRow
                  label="가입일"
                  value={
                    user?.created_at ? new Date(user.created_at).toLocaleDateString("ko-KR") : "-"
                  }
                />
                <InfoRow
                  label="계정 유형"
                  value={user?.role === "admin" ? "관리자" : "일반 사용자"}
                />

                {/* 보행 유형 변경 */}
                <div className="mt-4">
                  <p className="text-slate-500 dark:text-white/30 text-xs tracking-widest mb-3">보행 유형</p>
                  <div className="grid grid-cols-3 gap-3">
                    {USER_TYPE_OPTIONS.map(({ value, label, icon, desc }) => (
                      <Card
                        key={value}
                        className={
                          user?.user_type === value ? "border-[#4ade80]/50 bg-[#4ade80]/[0.06]" : ""
                        }
                      >
                        <CardContent className="p-4 text-center">
                          <div
                            className={`text-xl mb-2 ${
                              user?.user_type === value
                                ? "text-[#16a34a] dark:text-[#4ade80]"
                                : "text-slate-300 dark:text-white/20"
                            }`}
                          >
                            {icon}
                          </div>
                          <div className="text-xs font-bold mb-0.5 text-[hsl(var(--foreground))]">{label}</div>
                          <div className="text-[10px] text-slate-500 dark:text-white/30">{desc}</div>
                        </CardContent>
                      </Card>
                    ))}
                  </div>
                  <p className="text-slate-500 dark:text-white/20 text-[10px] mt-2">
                    보행 유형 변경은 아직 지원되지 않습니다 (v2 예정)
                  </p>
                </div>
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="preferences">
          <Card>
            <CardContent className="p-6">
              <div className="flex flex-col gap-6">
                <p className="text-slate-600 dark:text-white/30 text-xs">
                  기본 가중치를 설정하면 경로 찾기 시 자동으로 적용됩니다.
                </p>

                {PREF_CONFIGS.map(({ key, label, icon }) => (
                  <div key={key}>
                    <div className="flex items-center justify-between mb-3">
                      <div className="flex items-center gap-2">
                        <span className="text-slate-400 dark:text-white/40 text-sm">{icon}</span>
                        <span className="text-slate-800 dark:text-white/80 text-sm">{label}</span>
                      </div>
                      <span
                        className={`text-sm font-bold ${
                          localPrefs[key as keyof typeof localPrefs] === 0
                            ? "text-slate-400 dark:text-white/20"
                            : "text-[#16a34a] dark:text-[#4ade80]"
                        }`}
                      >
                        {LEVEL_LABELS[localPrefs[key as keyof typeof localPrefs]]}
                      </span>
                    </div>

                    <Slider
                      min={0}
                      max={3}
                      step={1}
                      value={[localPrefs[key as keyof typeof localPrefs]]}
                      onValueChange={(v) =>
                        setLocalPrefs((prev) => ({
                          ...prev,
                          [key]: v[0] ?? 0,
                        }))
                      }
                    />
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

                <Button
                  onClick={handleSavePrefs}
                  disabled={saving}
                  className="w-full tracking-widest py-6 rounded-xl"
                >
                  {saving ? "저장 중..." : "설정 저장 →"}
                </Button>
              </div>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="account">
          <Card className="border-red-500/10 bg-red-500/[0.02]">
            <CardContent className="p-6">
              <h3 className="text-red-400 text-sm font-bold mb-2">회원 탈퇴</h3>
              <p className="text-slate-600 dark:text-white/30 text-xs leading-relaxed mb-4">
                탈퇴 시 이메일 등 개인정보는 즉시 익명화되며 복구할 수 없습니다. 로그인 토큰도 모두
                파기됩니다.
              </p>
              <Button
                variant="outline"
                className="border-red-500/30 text-red-400 hover:bg-red-500/10"
                onClick={() => setShowDeleteModal(true)}
              >
                탈퇴 진행 →
              </Button>
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>

      <Dialog
        open={showDeleteModal}
        onOpenChange={(open) => {
          setShowDeleteModal(open);
          if (!open) setDeleteConfirm("");
        }}
      >
        <DialogContent className="border-red-500/20">
          <DialogHeader>
            <DialogTitle className="text-red-400">정말 탈퇴하시겠습니까?</DialogTitle>
            <DialogDescription>
              이 작업은 되돌릴 수 없습니다. 확인하려면 아래에{" "}
              <span className="text-slate-800 dark:text-white/70 font-bold">탈퇴합니다</span>를 입력해주세요.
            </DialogDescription>
          </DialogHeader>

          <div className="mt-4">
            <Input
              value={deleteConfirm}
              onChange={(e) => setDeleteConfirm(e.target.value)}
              placeholder="탈퇴합니다"
              className="bg-white border-slate-200 text-slate-900 placeholder:text-slate-400 focus-visible:ring-red-500/40 dark:bg-white/[0.02] dark:border-white/10 dark:text-white dark:placeholder:text-white/20"
            />
          </div>

          <DialogFooter className="mt-5">
            <Button
              variant="outline"
              className="border-slate-200 text-slate-600 hover:bg-slate-100 dark:border-white/10 dark:text-white/60 dark:hover:bg-white/[0.04]"
              onClick={() => {
                setShowDeleteModal(false);
                setDeleteConfirm("");
              }}
            >
              취소
            </Button>
            <Button
              variant="outline"
              className="border-red-500/30 text-red-400 hover:bg-red-500/10"
              onClick={handleDelete}
              disabled={deleteConfirm !== "탈퇴합니다" || deleting}
            >
              {deleting ? "처리 중..." : "탈퇴 확인"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

// ── 헬퍼 컴포넌트 ─────────────────────────────────────────────

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between py-3 border-b border-slate-200/80 dark:border-white/5">
      <span className="text-slate-500 dark:text-white/30 text-xs tracking-widest">{label}</span>
      <span className="text-slate-800 dark:text-white/70 text-xs">{value}</span>
    </div>
  );
}
