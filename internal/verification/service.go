package verification

import (
	"context"
	"log"
	"time"

	"github.com/archigosee/faydapay-backend/internal/credit"
	"github.com/archigosee/faydapay-backend/internal/domain"
)

type B2BService struct {
	UserRepo    domain.UserRepository
	ScoreEngine *credit.ScoreEngine
}

func (s *B2BService) VerifyUser(ctx context.Context, req domain.VerificationRequest) (*domain.VerificationResponse, error) {
	// 1. Check if user exists in FaydaPay's localized DB
	user, err := s.UserRepo.GetByFaydaSub(ctx, req.FaydaSub)
	if err != nil {
		// Log the error for internal tracking
		log.Printf("Error finding user %s: %v", req.FaydaSub, err)
		return &domain.VerificationResponse{Verified: false, Recommendation: "USER_NOT_FOUND"}, nil
	}
	if user == nil {
		return &domain.VerificationResponse{Verified: false, Recommendation: "USER_NOT_FOUND"}, nil
	}

	// 2. Fetch the current FaydaScore
	scoreProfile, err := s.ScoreEngine.CalculateScore(ctx, req.FaydaSub)
	if err != nil {
		log.Printf("Error calculating score for user %s: %v", req.FaydaSub, err)
		return nil, err
	}

	// 3. Log the Billable Event (Article 50 Compliance & Revenue Tracking)
	log.Printf("[REVENUE] Billable Verification: Bank %s checked User %s | Fee: 10 ETB", req.BankID, req.FaydaSub)

	return &domain.VerificationResponse{
		Verified:       true,
		FullName:       user.FullName,
		FaydaScore:     scoreProfile.Score,
		Recommendation: s.getRecommendation(scoreProfile.Score),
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
