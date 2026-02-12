package verification

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/archigosee/faydapay-backend/internal/auth"
	"github.com/archigosee/faydapay-backend/internal/domain"
	"github.com/archigosee/faydapay-backend/internal/risk"
)

type B2BService struct {
	UserRepo       domain.UserRepository
	RiskAggregator *risk.RiskAggregator
	ConsentService *auth.ConsentService
}

func (s *B2BService) VerifyUser(ctx context.Context, req domain.VerificationRequest) (*domain.VerificationResponse, error) {
	// 1. [GOLDEN FEATURE 2] Consent-as-a-Service Check (Bridge 2030)
	// Banks cannot query unless the user has actively approved access.
	// We use "Client-Initiated Backchannel Authentication" (CIBA) logic.

	// Check if consent exists
	hasConsent, err := s.ConsentService.CheckConsent(ctx, req.BankID, req.FaydaSub)
	if err != nil {
		return nil, fmt.Errorf("consent check failed: %w", err)
	}

	if !hasConsent {
		// CIBA Flow: Trigger Push Notification (Request Access)
		// We initiate the specialized "Consent Request" workflow here.
		_, err := s.ConsentService.RequestConsent(ctx, req.BankID, req.FaydaSub)
		if err != nil {
			log.Printf("Failed to trigger CIBA push: %v", err)
		}

		// Return 403 Forbidden with specific "Consent Pending" status
		// The bank must POLL or wait for webhook (out of scope for MVP, polling is fine)
		return &domain.VerificationResponse{
			Verified:       false,
			Recommendation: "CONSENT_REQUIRED",
			RiskProfile:    nil,
		}, nil
	}

	// 2. Check if user exists in FaydaPay's localized DB
	user, err := s.UserRepo.GetByFaydaSub(ctx, req.FaydaSub)
	if err != nil {
		log.Printf("Error finding user %s: %v", req.FaydaSub, err)
		return &domain.VerificationResponse{Verified: false, Recommendation: "USER_NOT_FOUND"}, nil
	}
	if user == nil {
		return &domain.VerificationResponse{Verified: false, Recommendation: "USER_NOT_FOUND"}, nil
	}

	// 2. [UPDATED] Fetch the full Risk Profile (Score + Global Debt)
	riskProfile, err := s.RiskAggregator.Assess(ctx, req.FaydaSub)
	if err != nil {
		log.Printf("Error calculating risk for user %s: %v", req.FaydaSub, err)
		return nil, err
	}

	// 3. Log the Billable Event (Article 50 Compliance & Revenue Tracking)
	log.Printf("[REVENUE] Billable Verification: Bank %s checked User %s | Fee: 10 ETB", req.BankID, req.FaydaSub)

	return &domain.VerificationResponse{
		Verified:       true,
		FullName:       user.FullName,
		FaydaScore:     riskProfile.FaydaScore,
		Recommendation: riskProfile.RiskTier, // Now uses Global Debt logic
		Timestamp:      time.Now(),
		FeeApplied:     "10.00 ETB",
	}, nil
}

func (s *B2BService) getRecommendation(score int) string {
	if score > 700 {
		return "PRIME_BORROWER"
	}
	if score > 500 {
		return "STANDARD_BORROWER"
	}
	return "HIGH_RISK"
}
