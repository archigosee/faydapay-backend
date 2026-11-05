CREATE TABLE IF NOT EXISTS external_debts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    fayda_sub TEXT NOT NULL,
    bank_id TEXT NOT NULL, -- e.g., 'CBE', 'DASHEN', 'WEGAGEN'
    amount NUMERIC(15,2) NOT NULL,
    status TEXT NOT NULL DEFAULT 'ACTIVE', -- ACTIVE, SETTLED, DEFAULTED
    reported_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT fk_debt_user FOREIGN KEY (fayda_sub) 
        REFERENCES users(fayda_sub) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_debts_fayda_sub ON external_debts(fayda_sub);
CREATE INDEX IF NOT EXISTS idx_debts_bank_id ON external_debts(bank_id);
