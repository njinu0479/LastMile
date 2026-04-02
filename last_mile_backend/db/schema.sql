-- PostGIS 익스텐션
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. nodes 테이블
CREATE TABLE IF NOT EXISTS nodes (
    id           TEXT PRIMARY KEY,
    lat          DOUBLE PRECISION NOT NULL,
    lng          DOUBLE PRECISION NOT NULL,
    type         TEXT NOT NULL,
    geom         GEOMETRY(Point, 4326) GENERATED ALWAYS AS
                     (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED,
    is_active    BOOLEAN DEFAULT TRUE
);
CREATE INDEX IF NOT EXISTS idx_nodes_geom ON nodes USING GIST(geom);

-- 2. edges 테이블
CREATE TABLE IF NOT EXISTS edges (
    id              TEXT PRIMARY KEY,
    from_node_id    TEXT REFERENCES nodes(id),
    to_node_id      TEXT REFERENCES nodes(id),
    distance_meters DOUBLE PRECISION NOT NULL,
    has_stair       BOOLEAN DEFAULT FALSE,
    slope_grade     DOUBLE PRECISION DEFAULT 0.0,
    light_density   DOUBLE PRECISION DEFAULT 0.5,
    cctv_density    DOUBLE PRECISION DEFAULT 0.5,
    is_main_road    BOOLEAN DEFAULT FALSE,
    is_in_park      BOOLEAN DEFAULT FALSE,
    is_active       BOOLEAN DEFAULT TRUE
);

-- 3. users 테이블 (gateways보다 먼저!)
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    user_type     TEXT NOT NULL DEFAULT 'standard',
    role          TEXT NOT NULL DEFAULT 'user',
    is_active     BOOLEAN DEFAULT TRUE,
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    updated_at    TIMESTAMPTZ DEFAULT NOW(),
    deleted_at    TIMESTAMPTZ
);

-- 4. gateways 테이블 (users 다음!)
CREATE TABLE IF NOT EXISTS gateways (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    lat         DOUBLE PRECISION NOT NULL,
    lng         DOUBLE PRECISION NOT NULL,
    type        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'pending',
    properties  JSONB,
    reported_by UUID REFERENCES users(id),
    reviewed_by UUID REFERENCES users(id),
    geom        GEOMETRY(Point, 4326) GENERATED ALWAYS AS
                    (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 4-1. gateway_events 테이블 (제보/승인/반려 로그)
CREATE TABLE IF NOT EXISTS gateway_events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    gateway_id  UUID NOT NULL REFERENCES gateways(id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL, -- reported | approved | rejected
    actor_id    UUID REFERENCES users(id),
    reason      TEXT,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_gateway_events_gateway_id ON gateway_events(gateway_id);

-- 5. areas 테이블
CREATE TABLE IF NOT EXISTS areas (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    boundary    GEOMETRY(Polygon, 4326) NOT NULL,
    obstacles   GEOMETRY(MultiPolygon, 4326),
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- 6. user_preferences 테이블
CREATE TABLE IF NOT EXISTS user_preferences (
    user_id          UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    stair_avoidance  SMALLINT DEFAULT 0 CHECK (stair_avoidance  BETWEEN 0 AND 3),
    slope_avoidance  SMALLINT DEFAULT 0 CHECK (slope_avoidance  BETWEEN 0 AND 3),
    safety_priority  SMALLINT DEFAULT 0 CHECK (safety_priority  BETWEEN 0 AND 3),
    main_road_prefer SMALLINT DEFAULT 0 CHECK (main_road_prefer BETWEEN 0 AND 3),
    updated_at       TIMESTAMPTZ DEFAULT NOW()
);

-- 7. refresh_tokens 테이블
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked    BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- 인덱스
CREATE INDEX IF NOT EXISTS idx_users_email     ON users(email) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_refresh_user_id ON refresh_tokens(user_id);

-- etl_logs 테이블 (etl/service.go의 writeLog에서 사용)
CREATE TABLE IF NOT EXISTS etl_logs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_name   TEXT NOT NULL,
    status     TEXT NOT NULL,
    message    TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- 누락된 인덱스들
CREATE UNIQUE INDEX IF NOT EXISTS idx_refresh_token_hash ON refresh_tokens(token_hash);
CREATE INDEX IF NOT EXISTS idx_gateways_geom ON gateways USING GIST(geom);
CREATE INDEX IF NOT EXISTS idx_edges_from_node ON edges(from_node_id) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_edges_to_node   ON edges(to_node_id)   WHERE is_active = TRUE;

-- 8. CCTV / 가로등 POI (scripts/import_songpa_safety.sh 등으로 적재)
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
CREATE INDEX IF NOT EXISTS idx_cctv_points_geom ON cctv_points USING GIST (geom);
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
CREATE INDEX IF NOT EXISTS idx_security_lights_geom ON security_lights USING GIST (geom);

-- 9. 경사 샘플 (cmd/import_slope_json)
CREATE TABLE IF NOT EXISTS slope_samples (
  lat       double precision NOT NULL,
  lng       double precision NOT NULL,
  slope_deg double precision NOT NULL,
  geom      geometry(Point, 4326) GENERATED ALWAYS AS (ST_SetSRID(ST_MakePoint(lng, lat), 4326)) STORED
);
CREATE INDEX IF NOT EXISTS idx_slope_samples_geom ON slope_samples USING GIST (geom);

-- updated_at 자동 갱신 트리거
CREATE OR REPLACE FUNCTION update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE OR REPLACE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();

CREATE OR REPLACE TRIGGER trg_user_preferences_updated_at
    BEFORE UPDATE ON user_preferences
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();