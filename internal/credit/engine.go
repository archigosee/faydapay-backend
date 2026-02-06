package credit

import (
	"context"
	"time"

	"github.com/archigosee/faydapay-backend/internal/domain"
)

type ScoreEngine struct {
	Telecom domain.DataProvider
}

type ScoreProfile struct {
	FaydaSub    string    `json:"fayda_sub"`
	Score       int       `json:"score"`
	CreditLimit float64   `json:"credit_limit_etb"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (e *ScoreEngine) CalculateScore(ctx context.Context, sub string) (*ScoreProfile, error) {
	// Fetch simulated history
	usage, err := e.Telecom.GetActivityHistory(ctx, sub)
	if err != nil {
		return nil, err
	}

	// Logic: Base score 300 + usage value
	finalScore := 300 + int(usage)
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
