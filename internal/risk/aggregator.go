package risk

import (
	"context"

	"github.com/archigosee/faydapay-backend/internal/credit"
	"github.com/archigosee/faydapay-backend/internal/domain"
)

type RiskAggregator struct {
	ScoreEngine *credit.ScoreEngine
	DebtRepo    domain.DebtRepository
}

type RiskProfile struct {
	FaydaSub          string  `json:"fayda_sub"`
	FaydaScore        int     `json:"fayda_score"`         // Existing 300–850
	CreditLimit       float64 `json:"credit_limit_etb"`    // Base limit from score
	GlobalDebtTotal   float64 `json:"global_debt_total"`   // Sum of all ACTIVE debts
	NetBorrowingPower float64 `json:"net_borrowing_power"` // CreditLimit - GlobalDebt
	RiskTier          string  `json:"risk_tier"`           // PRIME / STANDARD / HIGH_RISK / OVER_LEVERAGED
}

func (ra *RiskAggregator) Assess(ctx context.Context, sub string) (*RiskProfile, error) {
	// 1. Get Telco/Utility Score (The ability to pay)
	scoreProfile, err := ra.ScoreEngine.CalculateScore(ctx, sub)
	if err != nil {
		return nil, err
	}

	// 2. Get Global Debt Exposure (The willingness/capacity to pay)
	globalDebt, err := ra.DebtRepo.GetTotalExposure(ctx, sub)
	if err != nil {
		return nil, err
	}

	// 3. Calculate Net Borrowing Power
	// Formula: Net Power = Calculated Limit - Existing Debt
	netPower := scoreProfile.CreditLimit - globalDebt
	if netPower < 0 {
		netPower = 0
	}

	// 4. Determing Risk Tier
	riskTier := "PRIME"
	if scoreProfile.Score < 500 {
		riskTier = "HIGH_RISK"
	} else if globalDebt > (scoreProfile.CreditLimit * 0.7) {
		// If they have used more than 70% of their capacity, they are over-leveraged
		riskTier = "OVER_LEVERAGED"
	} else if scoreProfile.Score < 650 {
		riskTier = "STANDARD"
	}

	return &RiskProfile{
		FaydaSub:          sub,
		FaydaScore:        scoreProfile.Score,
		CreditLimit:       scoreProfile.CreditLimit,
		GlobalDebtTotal:   globalDebt,
		NetBorrowingPower: netPower,
		RiskTier:          riskTier,
	}, nil
}
