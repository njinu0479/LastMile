/** 관리자 지도(안전 데이터 / 반영 그래프) BBox 계산 — 백엔드 validateBBox maxSpanDeg=2.0 과 맞춤 */

export const MAX_BBOX_SPAN_DEG = 2.0;
const KM_PER_DEG_LAT = 111.32;

export type BBoxStrings = {
  minLat: string;
  minLng: string;
  maxLat: string;
  maxLng: string;
};

export function bboxFromCenterRadiusKm(
  centerLat: number,
  centerLng: number,
  radiusKm: number,
): { minLat: number; minLng: number; maxLat: number; maxLng: number } {
  const r = Math.max(0.01, radiusKm);
  const cos = Math.cos((centerLat * Math.PI) / 180);
  const lngScale = KM_PER_DEG_LAT * Math.max(0.02, Math.abs(cos));
  let dLat = r / KM_PER_DEG_LAT;
  let dLng = r / lngScale;
  dLat = Math.min(dLat, MAX_BBOX_SPAN_DEG / 2);
  dLng = Math.min(dLng, MAX_BBOX_SPAN_DEG / 2);
  return {
    minLat: centerLat - dLat,
    maxLat: centerLat + dLat,
    minLng: centerLng - dLng,
    maxLng: centerLng + dLng,
  };
}

export function stringsFromBBox(b: {
  minLat: number;
  minLng: number;
  maxLat: number;
  maxLng: number;
}): BBoxStrings {
  return {
    minLat: b.minLat.toFixed(6),
    minLng: b.minLng.toFixed(6),
    maxLat: b.maxLat.toFixed(6),
    maxLng: b.maxLng.toFixed(6),
  };
}

/** 현재 BBox에서 중심·반경(km, 대략) 추정 — 단순 UI 표시용 */
export function centerRadiusFromBBox(
  minLat: number,
  minLng: number,
  maxLat: number,
  maxLng: number,
): { lat: number; lng: number; rKm: number } {
  const lat = (minLat + maxLat) / 2;
  const lng = (minLng + maxLng) / 2;
  const halfLat = Math.abs(maxLat - minLat) / 2;
  const halfLng = Math.abs(maxLng - minLng) / 2;
  const rKm = Math.max(
    0.05,
    Math.max(
      halfLat * KM_PER_DEG_LAT,
      halfLng * KM_PER_DEG_LAT * Math.max(0.02, Math.abs(Math.cos((lat * Math.PI) / 180))),
    ),
  );
  return { lat, lng, rKm };
}

/** 서버 제한(한 변 최대 2°)을 넘지 않도록 중심 유지하며 축소 */
export function clampBBoxSpan(
  minLat: number,
  minLng: number,
  maxLat: number,
  maxLng: number,
  maxSpan = MAX_BBOX_SPAN_DEG,
): { minLat: number; minLng: number; maxLat: number; maxLng: number } {
  let a0 = minLat;
  let a1 = maxLat;
  let o0 = minLng;
  let o1 = maxLng;
  const spanLat = a1 - a0;
  const spanLng = o1 - o0;
  const midLat = (a0 + a1) / 2;
  const midLng = (o0 + o1) / 2;
  if (spanLat > maxSpan) {
    const h = maxSpan / 2;
    a0 = midLat - h;
    a1 = midLat + h;
  }
  if (spanLng > maxSpan) {
    const h = maxSpan / 2;
    o0 = midLng - h;
    o1 = midLng + h;
  }
  return { minLat: a0, maxLat: a1, minLng: o0, maxLng: o1 };
}
