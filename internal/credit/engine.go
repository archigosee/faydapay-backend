package credit

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/archigosee/faydapay-backend/internal/audit"
	"github.com/archigosee/faydapay-backend/internal/domain"
	"golang.org/x/sync/errgroup" // The "Senior" way to handle parallel tasks
)

type ScoreEngine struct {
	Telecom   domain.DataProvider
	Utilities domain.DataProvider
	Audit     *audit.AuditLogger
}

type ScoreProfile struct {
	FaydaSub    string    `json:"fayda_sub"`
	Score       int       `json:"score"`
	CreditLimit float64   `json:"credit_limit_etb"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (e *ScoreEngine) CalculateScore(ctx context.Context, sub string) (*ScoreProfile, error) {
	// 1. Create a group that handles errors and context cancellation
	g, ctx := errgroup.WithContext(ctx)

	var telcoUsage, utilUsage float64

	// 2. Fetch Telecom data in the background
	g.Go(func() error {
		var err error
		telcoUsage, err = e.Telecom.GetActivityHistory(ctx, sub)
		return err
	})

	// 3. Fetch Utility data in the background (Simulated)
	g.Go(func() error {
		var err error
		utilUsage, err = e.Utilities.GetActivityHistory(ctx, sub)
		return err
	})

	// 4. Wait for both to finish. If ANY fails, err is returned immediately.
	if err := g.Wait(); err != nil {
		return nil, err
	}

	// 5. Final Calculation (Weighted: 70% Telecom, 30% Utilities)
	finalScore := 300 + int((telcoUsage*0.7)+(utilUsage*0.3))
	if finalScore > 850 {
		finalScore = 850
	}

	return &ScoreProfile{
		FaydaSub:    sub,
		Score:       finalScore,
		CreditLimit: float64(finalScore) * 100, // E.g., Score 500 = 50,000 ETB limit
		UpdatedAt:   time.Now(),
	}, nil
}

// DisburseLoan validates the request against the user's FaydaScore credit limit,
// then triggers a mock disbursement via Telebirr/M-Pesa.
// Proclamation 1321 compliance: every disbursement is audit-logged.
func (e *ScoreEngine) DisburseLoan(ctx context.Context, sub string, amount float64) error {
	// 1. Final Risk Check — recalculate live score
	profile, err := e.CalculateScore(ctx, sub)
	if err != nil {
		return fmt.Errorf("risk check failed: %w", err)
	}

	if amount > profile.CreditLimit {
		log.Printf("[REJECTED] Loan denied for %s: requested %.2f, limit %.2f", sub, amount, profile.CreditLimit)
		if e.Audit != nil {
			e.Audit.Log(ctx, audit.LoanRejected, sub, "TELEBIRR", map[string]interface{}{"amount": amount, "limit": profile.CreditLimit}, nil)
		}
		return fmt.Errorf("loan amount %.2f ETB exceeds credit limit %.2f ETB", amount, profile.CreditLimit)
	}

	// 2. [MOCK] Call Telebirr/M-Pesa API for disbursement
	log.Printf("[DISBURSEMENT] Sending %.2f ETB to user %s via Telebirr...", amount, sub)

	// 3. Audit Log (Proclamation 1321 compliance)
	log.Printf("[AUDIT] Loan Disbursed: %s | Amount: %.2f ETB | Limit: %.2f ETB", sub, amount, profile.CreditLimit)
	if e.Audit != nil {
		e.Audit.Log(ctx, audit.LoanDisbursed, sub, "TELEBIRR", map[string]interface{}{"amount": amount, "limit": profile.CreditLimit}, nil)
	}

	return nil
}
