-- 경사 샘플 포인트 (slope.json 적재용). edges.slope_grade 갱신에 사용.

CREATE TABLE IF NOT EXISTS slope_samples (
  lat       double precision NOT NULL,
  lng       double precision NOT NULL,
  slope_deg double precision NOT NULL,
  geom      geometry(Point, 4326) GENERATED ALWAYS AS (st_setsrid(st_makepoint(lng, lat), 4326)) STORED
);

CREATE INDEX IF NOT EXISTS idx_slope_samples_geom ON slope_samples USING gist (geom);
