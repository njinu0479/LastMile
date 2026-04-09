// Last Mile — 루트: 라우팅 + 라우트 가드 (인증은 auth/AuthContext)

import { lazy, Suspense } from "react";
import {
  BrowserRouter,
  Routes,
  Route,
  Navigate,
  Outlet,
} from "react-router-dom";

import { AuthProvider, useAuth } from "./auth/AuthContext";
import LoginPage from "./pages/LoginPage";
import WelcomePage from "./pages/WelcomePage";
import RoutePage from "./pages/RoutePage";
import GatewayPage from "./pages/GatewayPage";
import ProfilePage from "./pages/ProfilePage";
import Layout from "./components/Layout";

const AdminGatewaysPage = lazy(() => import("./pages/AdminGatewaysPage"));
const AdminSafetyMapPage = lazy(() => import("./pages/AdminSafetyMapPage"));
const AdminGraphMapPage = lazy(() => import("./pages/AdminGraphMapPage"));
const AdminSystemPage = lazy(() => import("./pages/AdminSystemPage"));
const AdminLogsPage = lazy(() => import("./pages/AdminLogsPage"));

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
    <div className="min-h-screen bg-slate-50 dark:bg-[#0a0f1e] flex items-center justify-center">
      <div className="flex flex-col items-center gap-4">
        <div className="w-12 h-12 rounded-full border-2 border-[#4ade80]/30 border-t-[#4ade80] animate-spin" />
        <p className="text-[#16a34a] dark:text-[#4ade80]/60 text-sm font-mono tracking-widest">
          LOADING
        </p>
      </div>
    </div>
  );
}

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route element={<PublicOnlyRoute />}>
            <Route path="/login" element={<LoginPage />} />
          </Route>

          <Route element={<PrivateRoute />}>
            <Route element={<Layout />}>
              <Route path="/welcome" element={<WelcomePage />} />
              <Route path="/route" element={<RoutePage />} />
              <Route path="/gateways" element={<GatewayPage />} />
              <Route path="/profile" element={<ProfilePage />} />
            </Route>
          </Route>

          <Route element={<AdminOnlyRoute />}>
            <Route element={<Layout />}>
              <Route
                element={
                  <Suspense fallback={<AppLoader />}>
                    <Outlet />
                  </Suspense>
                }
              >
                <Route path="/admin/gateways" element={<AdminGatewaysPage />} />
                <Route path="/admin/safety-map" element={<AdminSafetyMapPage />} />
                <Route path="/admin/graph-map" element={<AdminGraphMapPage />} />
                <Route path="/admin/system" element={<AdminSystemPage />} />
                <Route path="/admin/logs" element={<AdminLogsPage />} />
              </Route>
            </Route>
          </Route>

          <Route path="/" element={<Navigate to="/welcome" replace />} />
          <Route path="*" element={<Navigate to="/welcome" replace />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  );
}
