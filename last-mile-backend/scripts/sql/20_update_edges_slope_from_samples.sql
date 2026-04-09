-- slope_samples와 간선(노드 연결 선분) 거리 기반으로 edges.slope_grade 갱신
-- slope_grade: 0(평지)~1(가파름), 엔진에서 오르막 회피 가중치에 곱해짐
--
-- 성능: 간선 CTE에 바로 샘플을 붙이면 ~수십만 간선 × 샘플 전수 비교로 수십 분~수 시간 걸릴 수 있음.
--       간선 지리를 TEMP + GiST(geography)로 두고 slope_samples 쪽에서 ST_DWithin 하면
--       인덱스 탐색 위주로 줄어듦.
--
-- radius_m: OSM 중심선과 경사 샘플 지점 오차를 감안 (20m는 종종 매칭 0건)
-- scale_deg: 이 각도(도)를 slope_grade=1.0으로 스케일

DO $$
DECLARE
  radius_m  double precision := 50.0;
  scale_deg double precision := 30.0;
BEGIN
  DROP TABLE IF EXISTS _lm_edge_geog;
  CREATE TEMP TABLE _lm_edge_geog (
    id   text NOT NULL PRIMARY KEY,
    geog geography(LineString, 4326) NOT NULL
  ) ON COMMIT DROP;

  INSERT INTO _lm_edge_geog (id, geog)
  SELECT
    e.id,
    ST_MakeLine(fn.geom, tn.geom)::geography
  FROM edges e
  JOIN nodes fn ON fn.id = e.from_node_id AND fn.is_active = TRUE
  JOIN nodes tn ON tn.id = e.to_node_id AND tn.is_active = TRUE
  WHERE e.is_active = TRUE;

  CREATE INDEX _lm_edge_geog_gix ON _lm_edge_geog USING gist (geog);
  ANALYZE _lm_edge_geog;

  UPDATE edges SET slope_grade = 0.0 WHERE is_active = TRUE;

  WITH near_max AS (
    SELECT
      eg.id AS edge_id,
      MAX(s.slope_deg) AS max_slope_deg
    FROM slope_samples s
    INNER JOIN _lm_edge_geog eg
      ON ST_DWithin(s.geom::geography, eg.geog, radius_m)
    GROUP BY eg.id
  )
  UPDATE edges e
  SET slope_grade = LEAST(GREATEST(nm.max_slope_deg / scale_deg, 0.0), 1.0)
  FROM near_max nm
  WHERE e.id = nm.edge_id;
END $$;

ANALYZE slope_samples;
