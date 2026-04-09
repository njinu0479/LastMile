-- Last Mile — PostgreSQL + PostGIS 스키마 (단일 소스)
-- Docker: Dockerfile.postgres → /docker-entrypoint-initdb.d/01_schema.sql
-- 수동: scripts/apply_lastmile_schema.sh

CREATE EXTENSION IF NOT EXISTS postgis;

-- ---------------------------------------------------------------------------
-- Graph (navigation)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS nodes (
  id         text PRIMARY KEY,
  lat        double precision NOT NULL,
  lng        double precision NOT NULL,
  type       text NOT NULL DEFAULT 'osm',
  is_active  boolean NOT NULL DEFAULT TRUE,
  geom       geometry(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED
);

CREATE INDEX IF NOT EXISTS idx_nodes_geom ON nodes USING gist (geom);
CREATE INDEX IF NOT EXISTS idx_nodes_active ON nodes (is_active) WHERE is_active = TRUE;

CREATE TABLE IF NOT EXISTS edges (
  id               text PRIMARY KEY,
  from_node_id     text NOT NULL REFERENCES nodes (id),
  to_node_id       text NOT NULL REFERENCES nodes (id),
  distance_meters  double precision NOT NULL,
  has_stair        boolean NOT NULL DEFAULT FALSE,
  slope_grade      double precision NOT NULL DEFAULT 0,
  light_density    double precision NOT NULL DEFAULT 0.5,
  cctv_density     double precision NOT NULL DEFAULT 0.5,
  is_main_road     boolean NOT NULL DEFAULT FALSE,
  is_in_park       boolean NOT NULL DEFAULT FALSE,
  is_active        boolean NOT NULL DEFAULT TRUE
);

CREATE INDEX IF NOT EXISTS idx_edges_from ON edges (from_node_id) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_edges_to ON edges (to_node_id) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_edges_active ON edges (is_active) WHERE is_active = TRUE;

-- ---------------------------------------------------------------------------
-- Users & auth
-- ---------------------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE IF NOT EXISTS users (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email         citext NOT NULL UNIQUE,
  password_hash text NOT NULL,
  user_type     text NOT NULL DEFAULT 'standard',
  role          text NOT NULL DEFAULT 'user',
  is_active     boolean NOT NULL DEFAULT TRUE,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz
);

CREATE INDEX IF NOT EXISTS idx_users_active_email ON users (email) WHERE deleted_at IS NULL AND is_active = TRUE;

CREATE TABLE IF NOT EXISTS user_preferences (
  user_id          uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  stair_avoidance  integer NOT NULL DEFAULT 0,
  slope_avoidance  integer NOT NULL DEFAULT 0,
  safety_priority  integer NOT NULL DEFAULT 0,
  main_road_prefer integer NOT NULL DEFAULT 0,
  updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  token_hash  text NOT NULL,
  expires_at  timestamptz NOT NULL,
  revoked     boolean NOT NULL DEFAULT FALSE,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_hash ON refresh_tokens (token_hash) WHERE revoked = FALSE;
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user ON refresh_tokens (user_id);

-- ---------------------------------------------------------------------------
-- Gateways
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS gateways (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  lat          double precision NOT NULL,
  lng          double precision NOT NULL,
  type         text NOT NULL,
  status       text NOT NULL DEFAULT 'pending',
  properties   jsonb NOT NULL DEFAULT '{}'::jsonb,
  reported_by  uuid REFERENCES users (id) ON DELETE SET NULL,
  reviewed_by  uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_gateways_status ON gateways (status);
CREATE INDEX IF NOT EXISTS idx_gateways_reporter ON gateways (reported_by);

CREATE TABLE IF NOT EXISTS gateway_events (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  gateway_id  uuid NOT NULL REFERENCES gateways (id) ON DELETE CASCADE,
  event_type  text NOT NULL,
  actor_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  reason      text,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_gateway_events_gateway ON gateway_events (gateway_id);

-- ---------------------------------------------------------------------------
-- Areas (minimal — geometry enrichment can be added later)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS areas (
  id        text PRIMARY KEY,
  name      text NOT NULL,
  is_active boolean NOT NULL DEFAULT TRUE
);

-- ---------------------------------------------------------------------------
-- Safety / slope (used by seed pipeline & admin map)
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS cctv_points (
  id            bigserial PRIMARY KEY,
  purpose       text NOT NULL,
  address       text,
  installed_ym  text,
  mgmt_org      text,
  lat           double precision NOT NULL,
  lng           double precision NOT NULL,
  geom          geometry(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED,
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
  geom          geometry(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED,
  source        text NOT NULL DEFAULT 'import',
  data_date     date
);

CREATE INDEX IF NOT EXISTS idx_security_lights_geom ON security_lights USING gist (geom);

CREATE TABLE IF NOT EXISTS slope_samples (
  lat       double precision NOT NULL,
  lng       double precision NOT NULL,
  slope_deg double precision NOT NULL,
  geom      geometry(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED
);

CREATE INDEX IF NOT EXISTS idx_slope_samples_geom ON slope_samples USING gist (geom);
