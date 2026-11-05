CREATE TABLE IF NOT EXISTS audit_log (
    id BIGSERIAL PRIMARY KEY,
    event_type TEXT NOT NULL,       -- e.g. USER_CREATED, LOAN_DISBURSED, B2B_VERIFY
    actor_id TEXT NOT NULL,         -- Who triggered it (fayda_sub or bank_id)
    target_id TEXT NOT NULL,        -- Who is affected
    payload JSONB,                  -- Event-specific data
    ip_address TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- THE SHIELD: Prevent any updates or deletes on logs
-- This makes the table "Append-Only" to satisfy NBE Directive FIS/XXX/2025
CREATE OR REPLACE RULE audit_no_update AS ON UPDATE TO audit_log DO INSTEAD NOTHING;
CREATE OR REPLACE RULE audit_no_delete AS ON DELETE TO audit_log DO INSTEAD NOTHING;

CREATE INDEX IF NOT EXISTS idx_audit_actor ON audit_log(actor_id);
CREATE INDEX IF NOT EXISTS idx_audit_target ON audit_log(target_id);
CREATE INDEX IF NOT EXISTS idx_audit_event ON audit_log(event_type);
