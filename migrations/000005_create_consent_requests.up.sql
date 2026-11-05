CREATE TABLE IF NOT EXISTS consent_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bank_id TEXT NOT NULL,
    fayda_sub TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED')),
    notification_id TEXT, -- To track the Push Notification
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT fk_consent_user FOREIGN KEY (fayda_sub) 
        REFERENCES users(fayda_sub) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_consent_lookup ON consent_requests(fayda_sub, bank_id, status);
