-- Loans Table
-- Tracks every disbursement lifecycle. Required for NBE regulatory reporting.
-- DisburseLoan in credit/engine.go currently mocks disbursement to Telebirr —
-- we persist the intent and outcome here.
CREATE TABLE IF NOT EXISTS loans (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fayda_sub       TEXT NOT NULL,
    bank_id         TEXT NOT NULL,            -- Originating FaydaPay B2B partner or 'FAYDAPAY_DIRECT'
    amount_etb      NUMERIC(15,2) NOT NULL,
    status          TEXT NOT NULL DEFAULT 'PENDING'
                        CHECK (status IN ('PENDING', 'DISBURSED', 'REPAID', 'DEFAULTED', 'REJECTED')),
    score_at_time   INT,                      -- FaydaScore snapshot at disbursement time
    disbursed_at    TIMESTAMP WITH TIME ZONE,
    due_date        TIMESTAMP WITH TIME ZONE,
    settled_at      TIMESTAMP WITH TIME ZONE,
    reject_reason   TEXT,                     -- Populated on REJECTED status
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,

    CONSTRAINT fk_loan_user FOREIGN KEY (fayda_sub)
        REFERENCES users(fayda_sub) ON DELETE RESTRICT  -- Protect financial records
);

-- Lookup by citizen (user's loan history)
CREATE INDEX IF NOT EXISTS idx_loans_fayda_sub ON loans(fayda_sub, created_at DESC);

-- Lookup by bank (B2B reporting)
CREATE INDEX IF NOT EXISTS idx_loans_bank_id ON loans(bank_id);

-- Compliance: filter by status for NBE reporting
CREATE INDEX IF NOT EXISTS idx_loans_status ON loans(status);
