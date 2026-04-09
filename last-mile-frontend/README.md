## Last Mile — 프론트엔드

Vite + React + TypeScript로 만든 웹 클라이언트입니다. 전체 실행은 루트 `README.md`, Docker Compose는 `README.docker.md`를 참고하세요.

### 환경 변수

- `VITE_*` 값은 **리포 루트** `.env`에 둡니다. (`vite.config.ts`에서 `envDir`을 루트로 지정)
- 필수/선택 항목은 루트 `.env.example`에 정리되어 있습니다.

### 개발

```bash
cd last-mile-frontend
npm install
npm run dev
```

### 스크립트

- `npm run dev`: 개발 서버
- `npm run build`: 타입체크 + 프로덕션 빌드
- `npm run lint`: ESLint
- `npm run format`: Prettier

### 디렉터리 트리 (핵심)

문서에는 **핵심 구조만** 적어두고, `node_modules/`, `dist/` 같은 로컬/산출물 폴더는 생략합니다.

```text
last-mile-frontend/
├── index.html
├── package.json
├── eslint.config.js
├── prettier.config.js
├── vite.config.ts
├── public/
└── src/
    ├── api/
    │   └── client.ts
    ├── auth/
    │   └── AuthContext.tsx
    ├── components/
    │   ├── Layout.tsx
    │   ├── admin/
    │   └── ui/
    ├── lib/
    ├── pages/
    │   ├── GatewayPage.tsx
    │   ├── LoginPage.tsx
    │   ├── ProfilePage.tsx
    │   ├── RoutePage.tsx
    │   ├── WelcomePage.tsx
    │   ├── AdminGatewaysPage.tsx
    │   ├── AdminGraphMapPage.tsx
    │   ├── AdminLogsPage.tsx
    │   ├── AdminSafetyMapPage.tsx
    │   └── AdminSystemPage.tsx
    ├── theme/
    │   └── ThemeProvider.tsx
    └── types/
        └── naver-maps.d.ts
```

### 주요 페이지

- `WelcomePage`: 로그인 후 첫 화면
- `RoutePage`: 장소 검색 + 경로 요청 + 지도 렌더링
- `GatewayPage`: 지름길 제보(유저) / 제보 처리(관리자)
- `ProfilePage`: 프로필/선호도(가중치) 설정
- `LoginPage`: 로그인/회원가입

### 지도(네이버)

- 네이버 지도 키는 `VITE_NAVER_MAP_CLIENT_ID`를 사용합니다.
- 키가 없으면 지도 로드가 제한될 수 있으니 `.env` 설정을 먼저 확인하세요.

# Last Mile — 프론트엔드

Vite + React + TypeScript. 전체 개요·실행 방법은 **리포지토리 루트 `README.md`**, 도커는 **리포지토리 루트 `README.docker.md`** 를 봅니다.

## 환경 변수

`VITE_*` 는 **리포 루트** `.env` 에 둡니다 (`vite.config.ts` 의 `envDir`).

## 스크립트

- `npm run dev` — 개발 서버
- `npm run build` — 타입체크 + 프로덕션 빌드
- `npm run lint` / `npm run format` — ESLint / Prettier

---

## 디렉터리 트리

last-mile-frontend
├── eslint.config.js
├── prettier.config.js
├── index.html ✅
├── node_modules
├── package-lock.json
├── package.json
├── public
├── README.md
├── src
│	├── api
│	│   └── client.ts ✅
│	├── App.css
│	├── App.tsx ✅
│	├── assets
│	│   ├── hero.png
│	│   ├── react.svg
│	│   └── vite.svg
│	├── components
│	│   └── Layout.tsx ✅
│	├── index.css
│	├── main.tsx
│	├── pages
│	│   ├── GatewayPage.tsx ✅
│	│   ├── LoginPage.tsx ✅
│	│   ├── ProfilePage.tsx ✅
│	│   ├── RoutePage.tsx ✅
│	│   └── WelcomePage.tsx ✅
│	├── types
│	│   └── naver-maps.d.ts ✅
│	└── vite-env.d.ts 
├── tsconfig.app.json
├── tsconfig.json
├── tsconfig.node.json
└── vite.config.ts 

---

# index.html

## Role
Last Mile 프로젝트의 웹 클라이언트 HTML 진입점(index.html).  
- React/Vite 기반 SPA의 root container 제공
- 외부 리소스(폰트, 지도 API) 로드
- Vite 모듈 번들(main.tsx) 연결

## Architecture
- `<head>`: 메타, 폰트 링크, 네이버 지도 API 동적 로드 스크립트
- `<body>`: React root `<div id="root">` + main.tsx 모듈 스크립트
- Google Fonts: IBM Plex Mono (코드/모노스페이스 UI용)
- Naver Maps: 동적 스크립트 생성, 환경변수(clientId) 미지원 시 기본값 사용
- Vite 환경 고려: index.html에서는 `import.meta.env` 직접 사용 불가 → window 변수로 우회

## Key Functions
- React SPA 진입점: `<div id="root"></div>`에 React 렌더링
- 외부 리소스 로드:
  - Google Fonts: `<link>` 태그
  - Naver Maps JS: 즉시 실행 함수(IIFE)로 script tag 동적 추가
- Vite 모듈 연결: `<script type="module" src="/src/main.tsx"></script>`
- 환경변수 대체: `window.__NAVER_MAP_CLIENT_ID__ || "g5mw92czny"` 사용

---
# vite.config.ts

## Role
Vite 빌드 도구 설정 파일(vite.config.ts).  
- React 프로젝트용 Vite 환경 구성
- TailwindCSS 통합

## Architecture
- `plugins` 배열에 Vite 플러그인 등록
  - `@vitejs/plugin-react`: React JSX/TSX 지원
  - `@tailwindcss/vite`: TailwindCSS 빌드 및 JIT 모드 통합
- ES 모듈 방식(`export default defineConfig({ ... })`)으로 Vite 구성

## Key Functions
- React 플러그인: JSX/TSX 변환, Fast Refresh 지원
- Tailwind 플러그인: TailwindCSS 스타일 처리, purge 및 JIT 적용
- Vite 빌드/서버 환경에서 해당 플러그인 활성화

---
# App.tsx

## Role
React 앱의 루트 컴포넌트.  
- 인증 컨텍스트 제공(AuthContext)  
- React Router v6 기반 라우팅 및 라우트 가드 구현

## Architecture
- `AuthProvider`  
  - 앱 전체에 인증 상태(User + Preferences + Loading)를 공유  
  - `login`, `logout`, `refreshProfile` 함수 제공  
  - 앱 시작 시 토큰 기반 세션 복구
- `PrivateRoute` / `PublicOnlyRoute`  
  - 인증 여부에 따라 접근 제어  
  - `isLoading` 상태 동안 로딩 화면 표시
- `AppLoader`  
  - 글로벌 로딩 스피너 UI 컴포넌트
- `Routes`  
  - Public: `/login`  
  - Private: `/welcome`, `/route`, `/gateways`, `/profile`  
  - `/` 및 undefined 경로 → `/welcome` 리다이렉트
- `Layout` 컴포넌트로 PrivateRoute 내부 레이아웃 공통 적용

## Key Functions
- `useAuth()` : AuthContext 사용 커스텀 훅, 인증 상태와 액션 제공
- `fetchProfile()` : API 호출로 사용자 정보 및 가중치 설정 로드
- `login(accessToken, refreshToken)` : 토큰 저장 후 사용자 프로필 갱신
- `logout()` : 토큰 삭제 + 인증 상태 초기화
- `refreshProfile()` : 세션 갱신용 프로필 재조회
- `PrivateRoute` / `PublicOnlyRoute` : 인증 기반 접근 제어
- `AppLoader` : 로딩 상태 시 화면 표시

---
# client.ts

## Role
Axios 기반 API 클라이언트 모듈.  
- JWT 인증 / Access Token 자동 갱신(Refresh)  
- Last Mile 백엔드 API 호출 래퍼

## Key Features

### Axios 인스턴스
- `api` : `baseURL` + JSON 헤더 + 10초 타임아웃
- 요청 인터셉터
  - `Authorization: Bearer <access_token>` 자동 주입
- 응답 인터셉터
  - 401 Unauthorized → Refresh Token 자동 시도
  - Token Rotation 지원 (Access + Refresh 토큰 재발급)
  - Refresh 실패 시 `clearTokens()` + `/login` 리다이렉트
  - 동시에 여러 요청이 401 시 큐 처리(`failedQueue`)

### 토큰 관리
- `clearTokens()` : LocalStorage에서 Access / Refresh 토큰 제거
- `isRefreshing` + `failedQueue`로 중복 Refresh 요청 방지

### TypeScript 타입 정의
- `UserType` : `"standard" | "wheelchair" | "stroller"`
- `TokenPair` : `{ access_token, refresh_token, expires_at }`
- `User` : 사용자 정보 (password 제외)
- `UserPreferences` : 가중치 설정
- `RouteResult` : 네비게이션 경로 결과

### API 엔드포인트
#### Users (`authAPI`)
- `signup(email, password, user_type)` → 회원가입 + TokenPair 반환
- `login(email, password)` → 로그인 + TokenPair
- `getMe()` → 인증된 사용자 정보 + Preferences
- `updatePreferences(prefs)` → 사용자 가중치 업데이트
- `deleteMe()` → 계정 삭제 요청

#### Navigation (`navigationAPI`)
- `getRoute(origin, destination, customWeights)` → 커스텀 가중치 기반 경로 생성

#### Spatial (`spatialAPI`)
- `search(query)` → POI / 주소 검색
- `reportGateway(data)` → 장애물/게이트웨이 신고
- `getPendingGateways()` → 승인 대기 게이트웨이 조회
- `approveGateway(id)` / `rejectGateway(id)` → 신고 승인/거부

---
# Layout.tsx

## Role
Layout.tsx는 Last Mile 애플리케이션의 **전체 레이아웃과 네비게이션 구조를 담당**합니다. 
데스크톱/모바일 반응형 UI, 사이드바, 상단 헤더, 하단 네비게이션, 사용자 아바타와 로그아웃 기능을 통합하며, React Router v6의 Outlet을 통해 하위 페이지를 렌더링합니다.

## Architecture
- **최상위 div**: `min-h-screen flex` → 전체 화면 flex 레이아웃
- **데스크톱 사이드바** (`<aside>`)
  - 로고 영역 + NAV 링크
  - 유저 정보 및 로그아웃 버튼
- **메인 콘텐츠 영역** (`<div class="flex-1 flex flex-col min-w-0">`)
  - **Header**: 페이지 타이틀, 앱 로고, 현재 시간
  - **Main**: Outlet을 통한 페이지 콘텐츠, 배경 도트 패턴
- **모바일 하단 네비게이션** (`<nav>`)
  - NAV 배열 기반 아이콘 + 라벨
  - 액티브 상태 강조

## Key Functions
- `getInitials(email?: string)` → 이메일 첫 글자로 아바타 이니셜 생성
- `getPageTitle(pathname: string)` → 현재 경로 기반 페이지 타이틀 반환
- `handleLogout()` → 로그아웃 수행 + `/login` 리다이렉트
- `NavLink` + `isActive` → 현재 페이지에 따른 스타일링, 액티브 강조
- Tailwind CSS 활용
  - 색상, 투명도, 글로우, 애니메이션, 반응형 대응
- 배경 도트 패턴 구현
- 데스크톱/모바일 모두에 적합한 반응형 레이아웃

---
# GatewayPage.tsx

## Role
GatewayPage.tsx는 **일반 유저의 지름길 제보와 어드민의 제보 관리 기능**을 담당합니다.  
- 일반 유저: 지도 클릭 → 위치 선택 → 지름길 유형 선택 → 제보 제출  
- 어드민: 대기 중 제보 목록 확인 → 승인/거절 처리

## Architecture
- **최상위 div**: `h-screen flex flex-col md:flex-row` → 좌측 패널 + 지도 영역
- **좌측 패널 (`aside`)**
  - **헤더**: 페이지 제목 및 안내 문구
  - **일반 유저 폼**
    - 선택된 위치 표시
    - 지름길 유형 선택 버튼
    - 메모 입력
    - 제출 버튼 + 상태 메시지
  - **어드민 패널**
    - 대기 중 제보 수 표시 + 새로고침 버튼
    - 대기 목록 로드 중 로딩 스피너
    - 목록 없을 경우 안내 메시지
    - 제보 카드: 위치, 유형, 상태, 승인/거절 버튼
- **지도 영역**
  - Naver Map 초기화
  - 클릭 위치 마커 표시
  - 일반 유저 대상 위치 안내 오버레이

## Key Functions
- `useEffect` → Naver 지도 초기화 및 클릭 이벤트 처리
- `handleReport()` → 일반 유저 제보 제출 처리
- `handleApprove(id)` / `handleReject(id)` → 어드민 승인/거절 처리
- `loadPending()` → 어드민 대기 목록 조회
- `useState` → 지도 클릭 위치, 제보 유형, 메모, 제출 상태, 대기 목록 등 상태 관리
- `GATEWAY_TYPES`, `STATUS_STYLE`, `STATUS_LABEL` → UI 렌더링용 상수 정의
- 지도 마커 생성/업데이트 및 삭제
- 제출 메시지/로딩 상태 표시

---
# LoginPage.tsx

## Role
LoginPage.tsx는 **로그인과 회원가입 UI/로직**을 담당합니다.  
- 로그인: 이메일/비밀번호 입력 → 서버 인증 → 토큰 저장 → `/welcome` 이동  
- 회원가입: 이메일/비밀번호/보행 유형 선택 → 서버 등록 → 토큰 저장 → `/welcome` 이동

## Architecture
- **최상위 div**: `min-h-screen flex items-center justify-center` → 배경 + 중앙 카드
- **배경**
  - 그리드 패턴 (`linear-gradient`)  
  - 블롭/글로우 효과 (`blur`, `absolute`)  
- **중앙 카드**
  - **헤더**: 아이콘 타일 + 앱명 + 슬로건
  - **탭**: 로그인 / 회원가입 선택
    - 슬라이딩 인디케이터 애니메이션
  - **폼**
    - 로그인: 이메일, 비밀번호, 에러 메시지, 제출 버튼
    - 회원가입: 이메일, 비밀번호, 보행 유형 선택, 에러 메시지, 제출 버튼
  - **하단 푸터**: 버전 및 저작권 정보

## Key Functions
- `handleLogin(e)` → 로그인 요청 + 에러/로딩 상태 관리
- `handleSignup(e)` → 회원가입 요청 + 에러/로딩 상태 관리
- `useState` → 탭, step 상태, 에러 메시지, 입력 값(email, password, userType)
- `Field` → 공통 입력 필드 컴포넌트 (라벨, 아이콘 포함)
- `ErrorMsg` → 에러 메시지 UI
- `SubmitBtn` → 제출 버튼 UI + 로딩 스피너 + shimmer 효과
- `USER_TYPE_OPTIONS` → 회원가입 시 선택 가능한 보행 유형 옵션

## UI/UX
- **애니메이션/호버**
  - 카드 내 탭 인디케이터 슬라이딩
  - 버튼 호버 시 gradient shimmer 효과
  - 회원가입 유형 선택 강조(border/shadow)
- **반응형**: 최대 너비 `max-w-md`로 모바일/데스크탑 적절 대응
- **색상 테마**: #0a0f1e 기반 다크 모드 + #4ade80 강조

---
# ProfilePage.tsx

## Role
ProfilePage.tsx는 **사용자 프로필 관리 및 계정 설정 UI/로직**을 담당합니다.  
주요 기능:
1. **프로필 확인**: 이메일, 가입일, 계정 유형, 보행 유형 표시
2. **경로 설정(Preferences)**: stair/slope/safety/main_road 가중치 조정 (0~3)
3. **회원 탈퇴**: 확인 모달 + 입력 검증 후 탈퇴 처리

## Architecture
- **최상위 div**: 다크 배경 + 중앙 최대 너비 (`max-w-2xl`)
- **헤더**: 이메일, 계정 유형, 관리자 표시
- **탭**: `profile` / `preferences` / `account`
  - 선택 시 `tab` 상태 변경 + `saveMsg` 초기화
- **프로필 탭**
  - InfoRow: 이메일, 가입일, 계정 유형
  - 보행 유형 표시 (현재는 변경 불가)
- **경로 설정 탭**
  - PREF_CONFIGS 기반 4단계 버튼 (OFF/하/중/상)
  - `localPrefs` 상태로 로컬 편집 후 저장
  - 저장 성공/실패 메시지 표시
- **계정 관리 탭**
  - 회원 탈퇴 버튼 → 모달
  - 모달에서 `"탈퇴합니다"` 입력 시 탈퇴 가능
- **모달**: fixed, backdrop-blur, confirm/cancel 버튼

## Key Functions
- `handleSavePrefs` → `authAPI.updatePreferences` + `refreshProfile` + 상태 메시지
- `handleDelete` → 입력 확인 후 `authAPI.deleteMe` + `logout` + navigate("/login")
- 로컬 상태: `localPrefs`, `deleteConfirm`, `saving`, `deleting`, `showDeleteModal`, `saveMsg`
- 헬퍼 컴포넌트: `InfoRow`

## UI/UX
- **탭 강조**: 선택된 탭 배경 #4ade80, 텍스트 #0a0f1e  
- **가중치 버튼**: 선택 시 배경 #4ade80 / 미선택 시 다크톤
- **회원 탈퇴 모달**
  - 배경 블러 + 반투명 검정
  - `"탈퇴합니다"` 입력 없으면 탈퇴 버튼 비활성화
  - 취소/확인 버튼 명확히 구분
- **색상 테마**: #0a0f1e 기반 다크 모드 + #4ade80 강조, 경고는 빨강 계열

---
# RoutePage.tsx

## Role
RoutePage.tsx는 **사용자 맞춤 경로 탐색 UI 및 지도 렌더링**을 담당합니다.  
주요 기능:
1. **출발지/도착지 검색**: `spatialAPI.search` 사용, 검색 결과 드롭다운
2. **가중치 설정**: stair/slope/safety/main_road 0~3 레벨
3. **경로 요청**: `navigationAPI.getRoute` 호출, 3종 경로(fastest/balanced/safe) 결과 표시
4. **지도 렌더링**: `react-naver-maps` 기반 Polyline 표시, 선택 경로 강조

## Architecture
- **최상위 div**: flex → 좌측 패널 + 지도 영역
- **좌측 패널 (aside)**:
  - 장소 검색(SearchField 컴포넌트)
  - 가중치 슬라이더 (4단계 버튼)
  - 경로 찾기 버튼 + 에러 표시
  - 경로 결과 카드 (선택 시 Polyline 강조)
- **지도 영역**
  - `mapRef` div에 네이버 지도 초기화
  - `polylinesRef`로 각 경로 Polyline 관리
  - 지도 로드 전 안내 메시지 표시

## Key States
- `originQuery` / `destQuery` → 입력 상태
- `origin` / `destination` → 선택된 장소
- `originResults` / `destResults` → 검색 결과
- `weights` → 가중치 레벨
- `routes` → 경로 결과 리스트
- `selectedRoute` → 선택된 경로
- `loading` / `error` → 요청 상태
- `mapRef` / `naverMapRef` / `polylinesRef` → 지도 관련 ref

## Key Functions
- `searchPlaces(query, isOrigin)` → 장소 검색, 결과 반영
- `handleFindRoute()` → API 호출 후 경로 상태 업데이트, 기본 균형 경로 선택
- Polyline effect → 선택 경로 강조, 지도 중심 이동

## UI/UX
- **검색 필드**: 선택 시 "◉", 미선택 "○"
- **가중치 슬라이더**: OFF~상, level 이하 녹색, 나머지 연한 배경
- **경로 결과**: 카드 클릭 시 선택, 색상 강조
- **지도**: Polyline strokeWeight 5px (선택), 3px (미선택)
- **로딩 상태**: 버튼에 spinning indicator
- **지도 로드 전 안내**: 클라이언트 ID 미설정 시 안내 문구

---
# WelcomePage.tsx

## Role
WelcomePage.tsx는 **로그인 후 첫 화면**으로서 앱의 특징과 가치를 소개하는 UI를 담당합니다.  
주요 기능:
1. **히어로 섹션**: 사용자 인사, 메인 타이틀, 서브타이틀, CTA 버튼(경로 찾기 시작)
2. **통계 섹션**: 주요 지표(STATS) 카드 표시
3. **기능 카드 섹션**: 앱의 주요 기능(FEATURES) 시각화
4. **알고리즘 섹션**: Total Cost 수식, 회피 강도 설명

## Architecture
- **최상위 div**: 전체 화면, 배경 #0a0f1e, IBM Plex Mono 폰트
- **히어로 섹션**
  - 배경 글로우 (`absolute` blur)
  - 유저 인사 배지: 이메일 + ADMIN 표시
  - 메인 타이틀: "단순한 최단 거리가 아닌 경로" 강조
  - 서브타이틀: Last Mile 앱의 가치 제시
  - CTA 버튼: `/route`로 이동, hover 시 shimmer 효과
- **통계 섹션**
  - 2~4컬럼 그리드
  - 카드: value 강조 + label, hover 시 배경/테두리 강조
- **기능 카드 섹션**
  - FEATURES 배열 반복 렌더링
  - 아이콘 + 타이틀 + 설명 + 왼쪽 액센트 바
  - hover 시 카드 살짝 상승, 그림자, 강조 색상
- **알고리즘 섹션**
  - Total_Cost 수식 시각화
  - 회피 강도에 따른 비용 상승 설명
  - 배경 장식 및 선형 gradient

## Key States / Hooks
- `useAuth()` → user 정보 (email, role)
- `useNavigate()` → 경로 찾기 버튼 이동

## UI/UX
- **CTA 버튼**: 그라디언트 + hover shimmer + active scale
- **카드 UI**: 반투명 배경, hover 시 강조, rounded corners
- **타이포그래피**
  - 히어로: bold, 큰 font-size, 일부 색 강조
  - 카드/섹션: monospace, 작은 font-size, 반투명 텍스트
- **알고리즘 시각화**: font-mono, 색상으로 Feature_Penalty / Intensity 구분

## Summary
WelcomePage는 앱의 **브랜드와 기능 소개**, **CTA 중심 UX**에 초점을 두고 설계되어 있으며,  
다음 페이지(RoutePage)로 자연스럽게 유도합니다.  
애니메이션과 색상 강조, 카드 hover 효과를 통해 인터랙티브한 느낌 제공.

---
# naver-maps.d.ts

## Role
TypeScript 전역 선언을 통해 네이버 지도 API 객체(`window.naver`)와 지도 관련 클래스(`Map`, `LatLng`, `Polyline`, `Marker`, `Point`) 및 이벤트(`Event.addListener`)를 타입 안전하게 사용 가능하도록 정의합니다.

## Architecture
- `window.naver`: 전역 naver 객체 타입
- `naver.maps` 네임스페이스:
  - 클래스
    - `Map`: 지도 생성 및 중심 좌표 설정
    - `LatLng`: 위도/경도 표현
    - `Polyline`: 지도 위 선 표시
    - `Marker`: 지도 위 마커 표시
    - `Point`: 화면 좌표 표현
  - `Event.addListener`: 지도 이벤트 등록

## Key Functions
- `Map(el: HTMLElement, opts: object)`: 지도 생성
- `Map.setCenter(latLng: LatLng)`: 지도 중심 이동
- `LatLng(lat: number, lng: number)`: 좌표 객체 생성
- `Polyline(opts: object)`: 선 객체 생성
- `Polyline.setMap(map: Map | null)`: 지도에 선 표시/제거
- `Marker(opts: object)`: 마커 객체 생성
- `Marker.setPosition(latLng: LatLng)`: 마커 위치 설정
- `Marker.setMap(map: Map | null)`: 지도에 마커 표시/제거
- `Point(x: number, y: number)`: 화면 좌표 생성
- `Event.addListener(target, eventName, listener)`: 지도 이벤트 리스너 등록

---
