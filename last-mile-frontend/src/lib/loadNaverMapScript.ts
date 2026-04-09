/**
 * 네이버 지도 JS v3 — 지도/지오코딩 쓰는 라우트에서만 동적 로드
 * submodules=geocoder 포함 (역지오코딩·TM128 변환)
 */

let readyPromise: Promise<void> | null = null;

export function loadNaverMapScript(): Promise<void> {
  if (typeof window === "undefined") {
    return Promise.reject(new Error("loadNaverMapScript: no window"));
  }
  if (typeof window.naver !== "undefined") {
    return Promise.resolve();
  }
  if (readyPromise) return readyPromise;

  readyPromise = new Promise((resolve, reject) => {
    const id = (import.meta.env.VITE_NAVER_MAP_CLIENT_ID as string | undefined)?.trim();
    if (!id) {
      readyPromise = null;
      reject(new Error("VITE_NAVER_MAP_CLIENT_ID가 비어 있습니다"));
      return;
    }

    const sel = 'script[data-lastmile-naver="v3"]';
    if (document.querySelector(sel)) {
      let tries = 0;
      const t = window.setInterval(() => {
        if (typeof window.naver !== "undefined") {
          window.clearInterval(t);
          resolve();
        } else if (++tries > 200) {
          window.clearInterval(t);
          readyPromise = null;
          reject(new Error("네이버 지도 API 준비 시간 초과"));
        }
      }, 50);
      return;
    }

    const script = document.createElement("script");
    script.src = `https://openapi.map.naver.com/openapi/v3/maps.js?ncpKeyId=${encodeURIComponent(id)}&submodules=geocoder`;
    script.async = true;
    script.dataset.lastmileNaver = "v3";
    script.onload = () => resolve();
    script.onerror = () => {
      script.remove();
      readyPromise = null;
      reject(new Error("네이버 지도 스크립트 로드 실패"));
    };
    document.head.appendChild(script);
  });

  return readyPromise;
}
