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
  buckets int := 32; -- 배치 처리 분할 수 (디스크 temp 폭증 방지)
  b int;
BEGIN
  -- 큰 조인/그룹바이에서 pgsql_tmp가 폭증할 수 있어, 한 번에 전 간선을 처리하지 말고 배치로 나눠 수행한다.
  -- work_mem을 올려 temp file 사용량을 줄인다(컨테이너 메모리 상황에 따라 조정 가능).
  PERFORM set_config('work_mem', '64MB', true);

  -- 시드(cmd/seed)와 동일한 사전 밀도로 초기화 후, POI 근접 건만 덮어씀.
  -- (재실행 시 이전 실행 잔여값으로 간선이 남지 않도록 함)
  UPDATE edges SET
    cctv_density = CASE WHEN is_main_road THEN 0.65 ELSE 0.25 END,
    light_density = CASE WHEN is_main_road THEN 0.75 ELSE 0.35 END
  WHERE is_active = TRUE;

  -- 1) 간선 geography를 TEMP에 한 번만 만들고 GiST 인덱스로 가속
  DROP TABLE IF EXISTS _lm_edge_geog;
  CREATE TEMP TABLE _lm_edge_geog (
    id    text NOT NULL PRIMARY KEY,
    geog  geography(LineString, 4326) NOT NULL,
    len_m double precision NOT NULL,
    bucket int NOT NULL
  ) ON COMMIT DROP;

  INSERT INTO _lm_edge_geog (id, geog, len_m, bucket)
  SELECT
    e.id,
    ST_MakeLine(fn.geom, tn.geom)::geography AS geog,
    GREATEST(ST_Length(ST_MakeLine(fn.geom, tn.geom)::geography), 1.0) AS len_m,
    -- hashtext는 음수가 나올 수 있고, 최솟값(abs 불가)도 있어 abs()를 쓰면 underflow가 날 수 있다.
    -- 안전하게 모듈로 연산으로 0..buckets-1 로 정규화한다.
    (((hashtext(e.id)::bigint % buckets) + buckets) % buckets)::int AS bucket
  FROM edges e
  JOIN nodes fn ON fn.id = e.from_node_id AND fn.is_active = TRUE
  JOIN nodes tn ON tn.id = e.to_node_id AND tn.is_active = TRUE
  WHERE e.is_active = TRUE;

  CREATE INDEX _lm_edge_geog_gix ON _lm_edge_geog USING gist (geog);
  CREATE INDEX _lm_edge_geog_bucket_ix ON _lm_edge_geog (bucket);
  ANALYZE _lm_edge_geog;

  -- 2) CCTV / 가로등을 bucket 단위로 업데이트(메모리/임시파일 분산)
  FOR b IN 0..(buckets-1) LOOP
    -- CCTV density
    WITH cctv_cnt AS (
      SELECT
        eg.id,
        COUNT(*)::double precision AS cnt,
        eg.len_m
      FROM cctv_points p
      JOIN _lm_edge_geog eg
        ON eg.bucket = b
       AND ST_DWithin(p.geom::geography, eg.geog, radius_m)
      GROUP BY eg.id, eg.len_m
    )
    UPDATE edges e
    SET cctv_density = LEAST(
      1.0,
      -- exp(x) underflow 방지: x를 최소 -700 정도로 clamp (float8에서 exp(-745) 부근부터 0)
      1.0 - EXP(GREATEST(-700.0, -k * ((c.cnt / (c.len_m / 1000.0)))))
    )
    FROM cctv_cnt c
    WHERE e.id = c.id;

    -- Security light density
    WITH light_cnt AS (
      SELECT
        eg.id,
        COUNT(*)::double precision AS cnt,
        eg.len_m
      FROM security_lights s
      JOIN _lm_edge_geog eg
        ON eg.bucket = b
       AND ST_DWithin(s.geom::geography, eg.geog, radius_m)
      GROUP BY eg.id, eg.len_m
    )
    UPDATE edges e
    SET light_density = LEAST(
      1.0,
      1.0 - EXP(GREATEST(-700.0, -k * ((l.cnt / (l.len_m / 1000.0)))))
    )
    FROM light_cnt l
    WHERE e.id = l.id;
  END LOOP;
END $$;

