package auth

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/archigosee/faydapay-backend/internal/audit"
)

type ConsentService struct {
	db    *sql.DB
	audit *audit.AuditLogger
}

func NewConsentService(db *sql.DB, audit *audit.AuditLogger) *ConsentService {
	return &ConsentService{db: db, audit: audit}
}

// CheckConsent verifies if a valid, approved consent exists for the bank/user pair
func (s *ConsentService) CheckConsent(ctx context.Context, bankID, faydaSub string) (bool, error) {
	query := `
		SELECT 1 FROM consent_requests
		WHERE bank_id = $1 AND fayda_sub = $2 
		AND status = 'APPROVED' 
		AND expires_at > NOW()
	`
	var exists int
	err := s.db.QueryRowContext(ctx, query, bankID, faydaSub).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// RequestConsent initiates the CIBA flow (Push Notification)
func (s *ConsentService) RequestConsent(ctx context.Context, bankID, faydaSub string) (string, error) {
	// 1. Check if a pending request already exists to avoid spam
	var pendingID string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM consent_requests WHERE bank_id=$1 AND fayda_sub=$2 AND status='PENDING'`, bankID, faydaSub).Scan(&pendingID)
	if err == nil {
		return pendingID, nil // Return existing pending request
	}

	// 2. Create new request
	id := "" // Postgres gen_random_uuid() handles it, but we need to return it
	query := `
		INSERT INTO consent_requests (bank_id, fayda_sub, status, expires_at)
		VALUES ($1, $2, 'PENDING', NOW() + INTERVAL '5 minutes')
		RETURNING id
	`
	err = s.db.QueryRowContext(ctx, query, bankID, faydaSub).Scan(&id)
	if err != nil {
		return "", err
	}

	// 3. Trigger "Push Notification" (Simulated via Log/Event)
	// In a real system, this calls Firebase Cloud Messaging (FCM)
	log.Printf("📲 [CIBA] Sending PUSH to User %s: 'Bank %s requests access. Approve?'", faydaSub, bankID)

	s.audit.Log(ctx, "CONSENT_REQUESTED", bankID, faydaSub, map[string]interface{}{"consent_id": id}, nil)
	return id, nil
}

// ApproveConsent is called when user taps "Approve" on mobile
func (s *ConsentService) ApproveConsent(ctx context.Context, consentID string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE consent_requests SET status='APPROVED' WHERE id=$1`, consentID)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return fmt.Errorf("consent request not found")
	}

	s.audit.Log(ctx, "CONSENT_APPROVED", "USER_MOBILE", consentID, nil, nil)
	return nil
}

// GetPendingRequests returns pending items for the mobile app polling/push inbox
func (s *ConsentService) GetPendingRequests(ctx context.Context, faydaSub string) ([]map[string]interface{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, bank_id, created_at FROM consent_requests WHERE fayda_sub=$1 AND status='PENDING'`, faydaSub)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []map[string]interface{}
	for rows.Next() {
		var id, bankID string
		var createdAt time.Time
		if err := rows.Scan(&id, &bankID, &createdAt); err != nil {
			return nil, err
		}
		requests = append(requests, map[string]interface{}{
			"id":         id,
			"bank_id":    bankID,
			"created_at": createdAt,
		})
	}
	return requests, nil
}
