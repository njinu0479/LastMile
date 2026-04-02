-- Update edges.light_density and edges.cctv_density using nearby points
--
-- Model:
--   - For each edge, build a LineString between from/to nodes.
--   - Count points within buffer radius (meters) around the line.
--   - Convert count-per-km to 0..1 via saturation curve.
--
-- Tuning:
--   - radius_m: search radius around the edge
--   - k: saturation factor (bigger = reaches 1.0 faster)

DO $$
DECLARE
  radius_m double precision := 30.0;
  k double precision := 0.25;
BEGIN
  -- 시드(cmd/seed)와 동일한 사전 밀도로 초기화 후, POI 근접 건만 덮어씀.
  -- (재실행 시 이전 실행 잔여값으로 간선이 남지 않도록 함)
  UPDATE edges SET
    cctv_density = CASE WHEN is_main_road THEN 0.65 ELSE 0.25 END,
    light_density = CASE WHEN is_main_road THEN 0.75 ELSE 0.35 END
  WHERE is_active = TRUE;

  -- CCTV density (적재된 cctv_points 전체 — 송파/서울 CSV의 모든 설치 지점 반영)
  WITH edge_geom AS (
    SELECT
      e.id,
      ST_MakeLine(fn.geom, tn.geom)::geography AS geog,
      GREATEST(ST_Length(ST_MakeLine(fn.geom, tn.geom)::geography), 1.0) AS len_m
    FROM edges e
    JOIN nodes fn ON fn.id = e.from_node_id AND fn.is_active = TRUE
    JOIN nodes tn ON tn.id = e.to_node_id AND tn.is_active = TRUE
    WHERE e.is_active = TRUE
  ),
  cctv_cnt AS (
    SELECT
      eg.id,
      COUNT(*)::double precision AS cnt,
      eg.len_m
    FROM edge_geom eg
    JOIN cctv_points p
      ON ST_DWithin(p.geom::geography, eg.geog, radius_m)
    GROUP BY eg.id, eg.len_m
  )
  UPDATE edges e
  SET cctv_density = LEAST(
    1.0,
    1.0 - EXP(-k * ((c.cnt / (c.len_m / 1000.0)))) -- count per km
  )
  FROM cctv_cnt c
  WHERE e.id = c.id;

  -- Security light density
  WITH edge_geom AS (
    SELECT
      e.id,
      ST_MakeLine(fn.geom, tn.geom)::geography AS geog,
      GREATEST(ST_Length(ST_MakeLine(fn.geom, tn.geom)::geography), 1.0) AS len_m
    FROM edges e
    JOIN nodes fn ON fn.id = e.from_node_id AND fn.is_active = TRUE
    JOIN nodes tn ON tn.id = e.to_node_id AND tn.is_active = TRUE
    WHERE e.is_active = TRUE
  ),
  light_cnt AS (
    SELECT
      eg.id,
      COUNT(*)::double precision AS cnt,
      eg.len_m
    FROM edge_geom eg
    JOIN security_lights s
      ON ST_DWithin(s.geom::geography, eg.geog, radius_m)
    GROUP BY eg.id, eg.len_m
  )
  UPDATE edges e
  SET light_density = LEAST(
    1.0,
    1.0 - EXP(-k * ((l.cnt / (l.len_m / 1000.0))))
  )
  FROM light_cnt l
  WHERE e.id = l.id;
END $$;

