CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    fayda_sub TEXT UNIQUE NOT NULL, -- OIDC Subject Identifier (Stable, unique)
    full_name TEXT NOT NULL,
    verified_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Optimized for frequent OIDC based lookups
CREATE INDEX IF NOT EXISTS idx_users_fayda_sub ON users(fayda_sub);
