-- Safety data tables (CCTV + security lights)
-- Assumes PostGIS extension exists (edges/nodes already use geometry)

CREATE TABLE IF NOT EXISTS cctv_points (
  id            bigserial PRIMARY KEY,
  purpose       text NOT NULL,
  address       text,
  installed_ym  text,
  mgmt_org      text,
  lat           double precision NOT NULL,
  lng           double precision NOT NULL,
  geom          geometry(Point, 4326) GENERATED ALWAYS AS (st_setsrid(st_makepoint(lng, lat), 4326)) STORED,
  source        text NOT NULL DEFAULT 'import',
  data_date     date
);

CREATE INDEX IF NOT EXISTS idx_cctv_points_geom ON cctv_points USING gist (geom);
CREATE INDEX IF NOT EXISTS idx_cctv_points_purpose ON cctv_points (purpose);

CREATE TABLE IF NOT EXISTS security_lights (
  id            bigserial PRIMARY KEY,
  address       text,
  install_type  text,
  mgmt_org      text,
  lat           double precision NOT NULL,
  lng           double precision NOT NULL,
  geom          geometry(Point, 4326) GENERATED ALWAYS AS (st_setsrid(st_makepoint(lng, lat), 4326)) STORED,
  source        text NOT NULL DEFAULT 'import',
  data_date     date
);

CREATE INDEX IF NOT EXISTS idx_security_lights_geom ON security_lights USING gist (geom);
