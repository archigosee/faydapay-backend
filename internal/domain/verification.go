package domain

import "time"

// VerificationRequest is what a third-party bank sends to FaydaPay
type VerificationRequest struct {
	FaydaSub  string `json:"fayda_sub"`
	BankID    string `json:"bank_id"`    // The unique ID of the requesting bank (e.g., "CBE-001")
	RequestID string `json:"request_id"` // For idempotency
}

// VerificationResponse is the high-value data you sell for 10 ETB
type VerificationResponse struct {
	Verified       bool        `json:"verified"`
	FullName       string      `json:"full_name,omitempty"`
	FaydaScore     int         `json:"fayda_score,omitempty"`
	Recommendation string      `json:"recommendation"` // e.g., "APPROVED_FOR_MICRO_LOAN"
	Timestamp      time.Time   `json:"timestamp"`
	FeeApplied     string      `json:"fee_applied"` // "10.00 ETB"
	RiskProfile    interface{} `json:"risk_profile,omitempty"`
}
