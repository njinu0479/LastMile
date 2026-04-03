// src/api/client.ts
// Last Mile — Axios 인스턴스 + JWT 인터셉터
// Access Token 만료 시 자동 Refresh → Token Rotation 지원

import axios from "axios";
import type { AxiosError, InternalAxiosRequestConfig } from "axios";

const BASE_URL = import.meta.env.VITE_API_URL ?? "http://localhost:8081";

export const api = axios.create({
  baseURL: `${BASE_URL}/api/v1`,
  headers: { "Content-Type": "application/json" },
  timeout: 60_000, // 60초
});

// ── 요청 인터셉터: Authorization 헤더 자동 주입 ─────────────────
api.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const token = localStorage.getItem("access_token");
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});

// ── 응답 인터셉터: 401 시 Refresh 시도 ──────────────────────────
let isRefreshing = false;
let failedQueue: Array<{
  resolve: (val: string) => void;
  reject: (err: unknown) => void;
}> = [];

const processQueue = (error: unknown, token: string | null) => {
  failedQueue.forEach((p) => (error ? p.reject(error) : p.resolve(token!)));
  failedQueue = [];
};

/** 이메일/비밀번호 등 자격 증명 요청의 401은 "토큰 만료"가 아니라 로그인 실패 → refresh/리다이렉트 금지 */
function isCredentialAuthRequest(config: InternalAxiosRequestConfig): boolean {
  const u = config.url ?? "";
  return u.includes("/users/login") || u.includes("/users/signup");
}

api.interceptors.response.use(
  (res) => res,
  async (error: AxiosError) => {
    const original = error.config as InternalAxiosRequestConfig & {
      _retry?: boolean;
    };

    if (error.response?.status === 401 && isCredentialAuthRequest(original)) {
      return Promise.reject(error);
    }

    if (error.response?.status === 401 && !original._retry) {
      if (isRefreshing) {
        return new Promise((resolve, reject) => {
          failedQueue.push({ resolve, reject });
        }).then((token) => {
          original.headers.Authorization = `Bearer ${token}`;
          return api(original);
        });
      }

      original._retry = true;
      isRefreshing = true;

      const refreshToken = localStorage.getItem("refresh_token");
      if (!refreshToken) {
        clearTokens();
        window.location.href = "/login";
        return Promise.reject(error);
      }

      try {
        const { data } = await axios.post(`${BASE_URL}/api/v1/users/refresh`, {
          refresh_token: refreshToken,
        });
        localStorage.setItem("access_token", data.access_token);
        localStorage.setItem("refresh_token", data.refresh_token);
        processQueue(null, data.access_token);
        original.headers.Authorization = `Bearer ${data.access_token}`;
        return api(original);
      } catch (err) {
        processQueue(err, null);
        clearTokens();
        window.location.href = "/login";
        return Promise.reject(err);
      } finally {
        isRefreshing = false;
      }
    }
    return Promise.reject(error);
  },
);

export const clearTokens = () => {
  localStorage.removeItem("access_token");
  localStorage.removeItem("refresh_token");
};

// ── API 함수들 ──────────────────────────────────────────────────

export type UserType = "standard" | "wheelchair" | "stroller";

export interface TokenPair {
  access_token: string;
  refresh_token: string;
  expires_at: string;
}

export interface User {
  id: string;
  email: string;
  user_type: UserType;
  role: "user" | "admin";
  is_active: boolean;
  created_at: string;
}

export interface UserPreferences {
  user_id: string;
  stair_avoidance: number;
  slope_avoidance: number;
  safety_priority: number;
  main_road_prefer: number;
  updated_at: string;
}

export interface RouteResult {
  type: string;
  coordinates: [number, number][];
  distance_meters: number;
  estimated_minutes: number;
  detour_index: number;
}

export interface RouteDetailResponse {
  path: { lat: number; lng: number }[];
  total_distance_meters: number;
  detour_index: number;
  summary: string;
}

export interface RouteResponse {
  shortest: RouteDetailResponse | null;
  balanced: RouteDetailResponse | null;
  safe: RouteDetailResponse | null;
  custom: RouteDetailResponse | null;
}

// Users
export const authAPI = {
  signup: (email: string, password: string, user_type: UserType, admin_code?: string) =>
    api.post<{ user: User; tokens: TokenPair }>("/users/signup", {
      email,
      password,
      user_type,
      ...(admin_code ? { admin_code } : {}),
    }),

  login: (email: string, password: string) =>
    api.post<TokenPair>("/users/login", { email, password }),

  getMe: () => api.get<{ user: User; preferences: UserPreferences }>("/users/me"),

  updatePreferences: (prefs: Partial<Omit<UserPreferences, "user_id" | "updated_at">>) =>
    api.patch<UserPreferences>("/users/me/preferences", prefs),

  deleteMe: () => api.delete("/users/me"),
};

// Navigation
export const navigationAPI = {
  getRoute: (
    origin: { lat: number; lng: number },
    destination: { lat: number; lng: number },
    baseWeights: Record<string, number>,
    customWeights: Record<string, number>,
  ) =>
    api.post<RouteResponse>("/navigation/route", {
      origin,
      destination,
      base_weights: baseWeights,
      custom_weights: customWeights,
    }),
};

// Spatial
export const spatialAPI = {
  search: (query: string, opts?: { signal?: AbortSignal }) =>
    api.get<{
      query: string;
      results: {
        title: string;
        address: string;
        roadAddress: string;
        tm128_x?: number;
        tm128_y?: number;
        lat: number;
        lng: number;
        category: string;
      }[];
      count: number;
    }>("/spatial/search", { params: { query }, signal: opts?.signal }),

  reportGateway: (data: {
    lat?: number;
    lng?: number;
    path_coords?: { lat: number; lng: number }[];
    type: string;
    properties?: Record<string, unknown>;
  }) => api.post("/spatial/gateways", data),

  // 사용자: 본인 pending(대기) 제보 수 제한 및 기록 조회용
  getMyPendingGatewaysCount: () =>
    api.get<{ pending_count: number }>("/spatial/gateways/me/pending_count"),

  getMyGateways: (status: "pending" | "approved" | "rejected" | "all" = "all") =>
    api.get<{
      count: number;
      gateways: {
        id: string;
        lat: number;
        lng: number;
        type: string;
        status: string;
        properties?: Record<string, unknown>;
        created_at?: string;
        updated_at?: string;
        decision_reason?: string;
        decision_at?: string;
      }[];
    }>("/spatial/gateways/me", { params: { status } }),

  getPendingGateways: () =>
    api.get<{
      gateways: {
        id: string;
        lat: number;
        lng: number;
        type: string;
        status: string;
        properties?: Record<string, unknown>;
      }[];
    }>("/spatial/gateways/pending"),

  getGateways: (status: "pending" | "approved" | "rejected" | "all" = "all") =>
    api.get<{
      gateways: {
        id: string;
        lat: number;
        lng: number;
        type: string;
        status: string;
        properties?: Record<string, unknown>;
        created_at?: string;
        updated_at?: string;
        decision_reason?: string;
        decision_at?: string;
      }[];
      count: number;
    }>("/spatial/gateways", { params: { status } }),

  approveGateway: (id: string, reason?: string) =>
    api.patch(`/spatial/gateways/${id}/status`, { status: "approved", reason }),

  rejectGateway: (id: string, reason?: string) =>
    api.patch(`/spatial/gateways/${id}/status`, { status: "rejected", reason }),

  getGatewayEvents: (id: string) =>
    api.get<{
      events: {
        id: string;
        gateway_id: string;
        event_type: string;
        actor_id?: string;
        reason?: string;
        created_at: string;
      }[];
    }>(`/spatial/gateways/${id}/events`),

  /** 관리자: DB에 적재된 CCTV·가로등·계단·경사 시각화용 (네이버 지도 불필요) */
  getAdminSafetyMap: (params?: {
    min_lat?: number;
    min_lng?: number;
    max_lat?: number;
    max_lng?: number;
    limit?: number;
  }) =>
    api.get<{
      min_lat: number;
      min_lng: number;
      max_lat: number;
      max_lng: number;
      limit: number;
      cctv: { lat: number; lng: number; purpose: string }[];
      security_lights: {
        lat: number;
        lng: number;
        install_type: string;
        address: string;
        mgmt_org: string;
      }[];
      stair_edges: {
        id: string;
        a_lat: number;
        a_lng: number;
        b_lat: number;
        b_lng: number;
        slope_grade?: number;
      }[];
      slope_edges: {
        id: string;
        a_lat: number;
        a_lng: number;
        b_lat: number;
        b_lng: number;
        slope_grade: number;
      }[];
      slope_sample_points: { lat: number; lng: number; slope_deg: number }[];
    }>("/spatial/safety-map", { params }),

  // 관리자/디버그: DB에 반영된 실제(=활성) 노드/엣지를 BBox로 로드해서 표시
  getGraphContext: (params: {
    min_lat: number;
    min_lng: number;
    max_lat: number;
    max_lng: number;
  }) =>
    api.get<{
      node_count: number;
      edge_count: number;
      bbox: {
        min_lat: number;
        min_lng: number;
        max_lat: number;
        max_lng: number;
      };
      nodes: { id: string; lat: number; lng: number; type: string }[];
      edges: {
        id: string;
        from_id: string;
        to_id: string;
        distance_meters: number;
        features: {
          HasStair?: boolean;
          SlopeGrade?: number;
          LightDensity?: number;
          CCTVDensity?: number;
          IsMainRoad?: boolean;
          IsInPark?: boolean;
        };
      }[];
    }>("/spatial/graph-context", { params }),

  // 관리자: 반영 그래프 편집 (노드/엣지 생성/삭제)
  createGraphNode: (data: { lat: number; lng: number; type?: string }) =>
    api.post<{ id: string; lat: number; lng: number; type: string }>("/spatial/graph/nodes", data),

  deleteGraphNode: (nodeId: string) =>
    api.delete<{ node_id: string; status: string }>(`/spatial/graph/nodes/${nodeId}`),

  createGraphEdge: (data: { from_id: string; to_id: string }) =>
    api.post<{
      id: string;
      from_id: string;
      to_id: string;
      distance_meters: number;
      features: {
        HasStair?: boolean;
        SlopeGrade?: number;
        LightDensity?: number;
        CCTVDensity?: number;
        IsMainRoad?: boolean;
        IsInPark?: boolean;
      };
    }>("/spatial/graph/edges", data),

  deleteGraphEdge: (edgeId: string) =>
    api.delete<{ edge_id: string; status: string }>(`/spatial/graph/edges/${edgeId}`),
};

/** 관리자: 서버(프로세스/컨테이너) 리소스 스냅샷 */
export interface SystemStatsResponse {
  collected_at: string;
  hostname: string;
  uptime_seconds: number;
  os: string;
  platform: string;
  kernel_version?: string;
  cpu_percent_avg: number;
  cpu_percent_per_core?: number[];
  mem_total_bytes: number;
  mem_used_bytes: number;
  mem_used_percent: number;
  swap_total_bytes: number;
  swap_used_bytes: number;
  swap_used_percent: number;
  disk_path: string;
  disk_total_bytes: number;
  disk_used_bytes: number;
  disk_used_percent: number;
  go_alloc_bytes: number;
  go_sys_bytes: number;
  go_num_goroutine: number;
  warnings?: string[];
}

/** 관리자: 최근 60초 HTTP 집계 (in-process) */
export interface HttpMetricsResponse {
  window_sec: number;
  requests_in_window: number;
  errors_in_window: number;
  error_rate_percent: number;
  requests_per_sec_instant: number;
  requests_per_sec_avg: number;
  avg_latency_ms: number;
  max_latency_ms: number;
}

/** 관리자: 액세스 로그 한 줄 */
export interface AccessLogEntry {
  id: number;
  ts: string;
  method: string;
  path: string;
  status: number;
  latency_ms: number;
}

export const adminAPI = {
  /** 일부 WAF/프록시가 /admin/ 또는 /internal/ 을 막아 404가 나는 경우가 있어 /system 사용 */
  getSystemStats: () => api.get<SystemStatsResponse>("/system/stats"),
  getHttpMetrics: () => api.get<HttpMetricsResponse>("/system/metrics"),
  getAccessLogs: (params?: { limit?: number; after_id?: number }) =>
    api.get<{ entries: AccessLogEntry[] }>("/system/logs", { params }),
};
