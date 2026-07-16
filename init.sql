CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Table: users 
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    email VARCHAR(255) UNIQUE NOT NULL,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    dob DATE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

-- Table: credentials (WebAuthn)
CREATE TABLE IF NOT EXISTS credentials (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id BYTEA UNIQUE NOT NULL, -- Binary rawID for FIDO2 lookups
    public_key BYTEA NOT NULL,           -- Binary public key
    sign_count BIGINT DEFAULT 0,
    device_name VARCHAR(255),
    backup_state BOOLEAN DEFAULT false,
    backup_eligible BOOLEAN DEFAULT false,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Table: refresh_tokens
CREATE TABLE IF NOT EXISTS refresh_tokens (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT UNIQUE NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked     BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ DEFAULT NOW()
);

-- Indexes for performance
CREATE INDEX idx_users_email ON users(email);
CREATE INDEX IF NOT EXISTS idx_users_deleted_at ON users(deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_credentials_user_id ON credentials(user_id);
CREATE INDEX idx_rt_user_id    ON refresh_tokens(user_id);
CREATE INDEX idx_rt_token_hash ON refresh_tokens(token_hash) WHERE revoked = false;


-- Table: player_profiles
CREATE TABLE IF NOT EXISTS player_profiles (
    user_id      UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    username     VARCHAR(32) UNIQUE NOT NULL,
    avatar_data  JSONB DEFAULT '{}',    -- Flexible: Stores clothes, hair, etc.
    level        INT NOT NULL DEFAULT 1,
    xp           BIGINT NOT NULL DEFAULT 0,
    coins        BIGINT NOT NULL DEFAULT 500, 
    gems         INT NOT NULL DEFAULT 0,
    reputation   INT NOT NULL DEFAULT 100,   
    last_login_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);

-- Table: player_stats
CREATE TABLE IF NOT EXISTS player_stats (
    user_id         UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    quests_done     INT NOT NULL DEFAULT 0,
    distance_km     FLOAT NOT NULL DEFAULT 0.0,
    parties_joined  INT NOT NULL DEFAULT 0,
    places_visited  INT NOT NULL DEFAULT 1,
    playtime_mins   BIGINT NOT NULL DEFAULT 0,
    last_location   JSONB DEFAULT '{"x":0, "y":0, "z":0}', -- Respawn position
    casual_mmr      DOUBLE PRECISION NOT NULL DEFAULT 1000,
    ranked_mmr      DOUBLE PRECISION NOT NULL DEFAULT 1000,
    updated_at      TIMESTAMPTZ DEFAULT NOW()
);

-- Table: inventory_items
CREATE TABLE IF NOT EXISTS inventory_items (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    item_id      VARCHAR(128) NOT NULL, 
    item_type    VARCHAR(64) NOT NULL,  -- 'car', 'clothing', 'prop', 'house'
    metadata     JSONB DEFAULT '{}',    -- Stores color, durability, etc.
    quantity     INT NOT NULL DEFAULT 1,
    is_equipped  BOOLEAN NOT NULL DEFAULT FALSE,
    acquired_at  TIMESTAMPTZ DEFAULT NOW(),

    UNIQUE (user_id, item_id)
);

-- Table: friends 
CREATE TABLE IF NOT EXISTS friends (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    friend_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status       VARCHAR(16) NOT NULL DEFAULT 'pending', -- pending | accepted | blocked
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW(),

    PRIMARY KEY (user_id, friend_id),
    CHECK (user_id <> friend_id)
);

-- Table: reward_history
CREATE TABLE IF NOT EXISTS reward_history (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason VARCHAR(32) NOT NULL,
    source_id VARCHAR(128) NOT NULL,
    xp BIGINT NOT NULL DEFAULT 0,
    coins BIGINT NOT NULL DEFAULT 0,
    gems INT NOT NULL DEFAULT 0,
    reputation INT NOT NULL DEFAULT 0,
    reward_data JSONB DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (user_id, reason, source_id)
);

-- Indexes for performance
CREATE INDEX IF NOT EXISTS idx_inventory_type ON inventory_items(user_id, item_type);
CREATE INDEX IF NOT EXISTS idx_friends_status ON friends(user_id, status);
CREATE INDEX idx_friends_user ON friends(user_id);
CREATE INDEX IF NOT EXISTS idx_reward_history_user ON reward_history(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_reward_history_reason ON reward_history(reason);

-- Auto-update updated_at helper
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS TRIGGER AS $$
BEGIN NEW.updated_at = NOW(); RETURN NEW; END; $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_prof_upd BEFORE UPDATE ON player_profiles FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_stat_upd BEFORE UPDATE ON player_stats FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_frnd_upd BEFORE UPDATE ON friends FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Party system
CREATE TABLE IF NOT EXISTS parties (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    leader_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status       VARCHAR(16) NOT NULL DEFAULT 'open', -- open | in_match | disbanded
    max_size     INT NOT NULL DEFAULT 4,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS party_members (
    party_id     UUID NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    joined_at    TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (party_id, user_id)
);

CREATE INDEX idx_party_leader ON parties(leader_id);
CREATE INDEX idx_party_members_user ON party_members(user_id);

CREATE TRIGGER trg_party_upd BEFORE UPDATE ON parties
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();


-- Table: processed_matches (idempotency guard for db-sync-worker)
CREATE TABLE IF NOT EXISTS processed_matches (
    match_id UUID PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS match_results (
    match_id UUID PRIMARY KEY,
    mode VARCHAR(32) NOT NULL,
    region VARCHAR(32) NOT NULL,
    ended_at TIMESTAMPTZ NOT NULL,
    player_count INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE party_invites (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    party_id         UUID NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    invited_by       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invited_user_id  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status           TEXT NOT NULL DEFAULT 'pending',
    created_at       TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (party_id, invited_user_id)
);

-- Table: notifications
CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type VARCHAR(64) NOT NULL,
    title VARCHAR(128) NOT NULL,
    message TEXT NOT NULL,
    data JSONB NOT NULL DEFAULT '{}',
    source_id VARCHAR(128),
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    read_at TIMESTAMPTZ,
    UNIQUE (user_id, type, source_id)
);

CREATE INDEX IF NOT EXISTS idx_notifications_user_created ON notifications(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_user_unread ON notifications(user_id, is_read, created_at DESC);