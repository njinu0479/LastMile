// src/App.tsx
// Last Mile — 루트 컴포넌트: 인증 컨텍스트 + React Router v6

import { createContext, useContext, useEffect, useState } from "react";
import type { ReactNode } from "react";
import {
  BrowserRouter,
  Routes,
  Route,
  Navigate,
  Outlet,
} from "react-router-dom";
import { authAPI, clearTokens, type User, type UserPreferences } from "./api/client";

import LoginPage from "./pages/LoginPage";
import WelcomePage from "./pages/WelcomePage";
import RoutePage from "./pages/RoutePage";
import GatewayPage from "./pages/GatewayPage";
import AdminGatewaysPage from "./pages/AdminGatewaysPage";
import AdminSafetyMapPage from "./pages/AdminSafetyMapPage";
import AdminGraphMapPage from "./pages/AdminGraphMapPage";
import ProfilePage from "./pages/ProfilePage";
import Layout from "./components/Layout";

// ============================================================
// Auth Context
// ============================================================

interface AuthState {
  user: User | null;
  preferences: UserPreferences | null;
  isLoading: boolean;
  login: (accessToken: string, refreshToken: string) => Promise<void>;
  logout: () => void;
  refreshProfile: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

export const useAuth = (): AuthState => {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within AuthProvider");
  return ctx;
};

function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [preferences, setPreferences] = useState<UserPreferences | null>(null);

  const [isLoading, setIsLoading] = useState(true); // <- 실제 서비스에서는 여기 true!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!>

  const fetchProfile = async () => {
    try {
      const { data } = await authAPI.getMe();
      setUser(data.user);
      setPreferences(data.preferences);
    } catch {
      setUser(null);
      setPreferences(null);
      clearTokens();
    }
  };

  // 앱 시작 시 저장된 토큰으로 세션 복구
  useEffect(() => {
    const token = localStorage.getItem("access_token");
    if (token) {
      fetchProfile().finally(() => setIsLoading(false));
    } else {
      setIsLoading(false);
    }
  }, []);

  const login = async (accessToken: string, refreshToken: string) => {
    localStorage.setItem("access_token", accessToken);
    localStorage.setItem("refresh_token", refreshToken);
    await fetchProfile();
  };

  const logout = () => {
    clearTokens();
    setUser(null);
    setPreferences(null);
  };

  const refreshProfile = () => fetchProfile();

  return (
    <AuthContext.Provider
      value={{ user, preferences, isLoading, login, logout, refreshProfile }}
    >
      {children}
    </AuthContext.Provider>
  );
}

// ============================================================
// 라우트 가드
// ============================================================

function PrivateRoute() {
  const { user, isLoading } = useAuth();
  if (isLoading) return <AppLoader />;
  return user ? <Outlet /> : <Navigate to="/login" replace />;
}

function PublicOnlyRoute() {
  const { user, isLoading } = useAuth();
  if (isLoading) return <AppLoader />;
  return user ? <Navigate to="/welcome" replace /> : <Outlet />;
}

function AdminOnlyRoute() {
  const { user, isLoading } = useAuth();
  if (isLoading) return <AppLoader />;
  if (!user) return <Navigate to="/login" replace />;
  return user.role === "admin" ? <Outlet /> : <Navigate to="/welcome" replace />;
}

function AppLoader() {
  return (
    <div className="min-h-screen bg-[#0a0f1e] flex items-center justify-center">
      <div className="flex flex-col items-center gap-4">
        <div className="w-12 h-12 rounded-full border-2 border-[#4ade80]/30 border-t-[#4ade80] animate-spin" />
        <p className="text-[#4ade80]/60 text-sm font-mono tracking-widest">
          LOADING
        </p>
      </div>
    </div>
  );
}

// ============================================================
// 앱 루트
// ============================================================

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          {/* 비로그인 전용 */}
          <Route element={<PublicOnlyRoute />}>
            <Route path="/login" element={<LoginPage />} />
          </Route>

          {/* 로그인 필요 */}
          <Route element={<PrivateRoute />}>
            <Route element={<Layout />}>
              <Route path="/welcome" element={<WelcomePage />} />
              <Route path="/route" element={<RoutePage />} />
              <Route path="/gateways" element={<GatewayPage />} />
              <Route path="/profile" element={<ProfilePage />} />
            </Route>
          </Route>

          {/* 관리자 전용 */}
          <Route element={<AdminOnlyRoute />}>
            <Route element={<Layout />}>
              <Route path="/admin/gateways" element={<AdminGatewaysPage />} />
              <Route path="/admin/safety-map" element={<AdminSafetyMapPage />} />
              <Route path="/admin/graph-map" element={<AdminGraphMapPage />} />
            </Route>
          </Route>

          {/* 기본 리다이렉트 */}
          <Route path="/" element={<Navigate to="/welcome" replace />} />
          <Route path="*" element={<Navigate to="/welcome" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}