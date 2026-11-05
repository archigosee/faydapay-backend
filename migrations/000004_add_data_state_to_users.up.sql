ALTER TABLE users ADD COLUMN IF NOT EXISTS data_state TEXT DEFAULT 'ACTIVE';
-- data_state values: 'ACTIVE', 'REDACTED', 'ARCHIVED'

CREATE INDEX IF NOT EXISTS idx_users_data_state ON users(data_state);
CREATE INDEX IF NOT EXISTS idx_users_verified_at ON users(verified_at);
