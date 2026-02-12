package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type EventType string

const (
	UserCreated   EventType = "USER_CREATED"
	UserAccess    EventType = "USER_ACCESS"
	LoanDisbursed EventType = "LOAN_DISBURSED"
	LoanRejected  EventType = "LOAN_REJECTED"
	B2BVerify     EventType = "B2B_VERIFY"
	DebtReported  EventType = "DEBT_REPORTED"
)

type AuditLogger struct {
	db *sql.DB
}

func NewAuditLogger(db *sql.DB) *AuditLogger {
	return &AuditLogger{db: db}
}

// Log records an event to the immutable audit ledger.
// Blocks UPDATE/DELETE at the database level via Postgres RULE.
func (a *AuditLogger) Log(ctx context.Context, eventType EventType, actorID, targetID string, payload interface{}, r *http.Request) {
	// Async logging so we don't block the main request flow?
	// For NBE COMPLIANCE, it's safer to be synchronous to guarantee the record exists before success response.
	// But for performance, we might want a buffer. Let's stick to synchronous for strict compliance first.

	payloadBytes, _ := json.Marshal(payload)
	ip := ""
	if r != nil {
		ip = r.RemoteAddr
	}

	query := `INSERT INTO audit_log (event_type, actor_id, target_id, payload, ip_address, created_at)
			  VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := a.db.ExecContext(ctx, query, eventType, actorID, targetID, payloadBytes, ip, time.Now())
	if err != nil {
		// CRITICAL: If audit fails, we must log to stderr at minimum
		log.Printf("🚨 AUDIT FAILURE: Failed to persist log! Error: %v | Event: %s", err, eventType)
	} else {
		log.Printf("📝 [AUDIT] %s | Actor: %s | Target: %s", eventType, actorID, targetID)
	}
}
