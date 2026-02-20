-- Banks Table
-- Registers B2B partners (banks, MFIs, fintechs) that use the FaydaPay API.
-- bank_id is currently a free-text field in external_debts and consent_requests;
-- this table turns it into a first-class entity with API key management and tiering.
CREATE TABLE IF NOT EXISTS banks (
    id              TEXT PRIMARY KEY,         -- e.g. 'CBE', 'DASHEN', 'AWASH', 'TELEBIRR'
    name            TEXT NOT NULL,            -- Display name: "Commercial Bank of Ethiopia"
    api_key_hash    TEXT,                     -- SHA-256 hash of the API key (never store plaintext)
    tier            TEXT NOT NULL DEFAULT 'STANDARD'
                        CHECK (tier IN ('STANDARD', 'PREMIUM', 'SANDBOX')),
    -- STANDARD: pay per query, PREMIUM: volume discount, SANDBOX: free for testing
    monthly_limit   INT DEFAULT 1000,         -- API call quota per month
    calls_this_month INT DEFAULT 0,           -- Counter reset monthly by the data janitor
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    onboarded_at    TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,
    notes           TEXT                      -- Internal compliance notes
);

-- Seed the sandbox test bank used in dev/testing
INSERT INTO banks (id, name, tier, is_active, notes)
VALUES
    ('SANDBOX_BANK_001', 'FaydaPay Sandbox Bank', 'SANDBOX', TRUE, 'Auto-seeded for local dev and CI testing'),
    ('CBE',              'Commercial Bank of Ethiopia', 'PREMIUM', TRUE, 'Onboarded pending API key rotation'),
    ('DASHEN',           'Dashen Bank', 'STANDARD', TRUE, ''),
    ('AWASH',            'Awash International Bank', 'STANDARD', TRUE, '')
ON CONFLICT (id) DO NOTHING;
