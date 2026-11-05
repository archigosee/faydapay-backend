-- Credit Score History Table
-- Stores each calculated FaydaScore so users can see their trend over time.
-- Rather than recalculating on every API call, the engine writes here and
-- the API serves the latest record (recalculating only when data expires).
CREATE TABLE IF NOT EXISTS credit_scores (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fayda_sub       TEXT NOT NULL,
    score           INT NOT NULL CHECK (score BETWEEN 300 AND 850),
    credit_limit_etb NUMERIC(15,2) NOT NULL,
    telecom_score   NUMERIC(5,2),    -- Raw telecom contribution (0–500)
    utility_score   NUMERIC(5,2),    -- Raw utility contribution (0–500)
    data_version    TEXT DEFAULT 'v1', -- Score model version for auditability
    calculated_at   TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,

    CONSTRAINT fk_score_user FOREIGN KEY (fayda_sub)
        REFERENCES users(fayda_sub) ON DELETE RESTRICT  -- Never hard-delete a score
);

-- Primary lookup: get latest score for a user
CREATE INDEX IF NOT EXISTS idx_scores_fayda_sub_date ON credit_scores(fayda_sub, calculated_at DESC);

-- Compliance: allow regulatory queries by score range
CREATE INDEX IF NOT EXISTS idx_scores_score ON credit_scores(score);
