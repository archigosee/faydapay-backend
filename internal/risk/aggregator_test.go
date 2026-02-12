package risk

import (
	"context"
	"testing"

	"github.com/archigosee/faydapay-backend/internal/credit"
	"github.com/archigosee/faydapay-backend/internal/domain"
)

// MockDebtRepo implements domain.DebtRepository for testing
type MockDebtRepo struct {
	exposure float64
}

func (m *MockDebtRepo) ReportDebt(ctx context.Context, debt *domain.ExternalDebt) error {
	return nil
}

func (m *MockDebtRepo) GetDebtsByFaydaSub(ctx context.Context, sub string) ([]domain.ExternalDebt, error) {
	return nil, nil
}

func (m *MockDebtRepo) GetTotalExposure(ctx context.Context, sub string) (float64, error) {
	return m.exposure, nil
}

// MockProvider for ScoreEngine
type MockProvider struct {
	val float64
}

func (m *MockProvider) GetActivityHistory(ctx context.Context, sub string) (float64, error) {
	return m.val, nil
}

func TestAssess_PrimeBorrower(t *testing.T) {
	// Scenario: High Score (Telco=500, Util=500 -> Score ~800), Low Debt (0)
	// Score = 300 + (350 + 150) = 800. Limit = 80,000.

	scoreEngine := &credit.ScoreEngine{
		Telecom:   &MockProvider{val: 500},
		Utilities: &MockProvider{val: 500},
		Audit:     nil,
	}

	aggregator := &RiskAggregator{
		ScoreEngine: scoreEngine,
		DebtRepo:    &MockDebtRepo{exposure: 0},
	}

	profile, err := aggregator.Assess(context.Background(), "sub-123")
	if err != nil {
		t.Fatalf("Assess failed: %v", err)
	}

	if profile.RiskTier != "PRIME" {
		t.Errorf("Expected PRIME, got %s", profile.RiskTier)
	}
	if profile.NetBorrowingPower != 80000 { // Score 800 * 100 = 80000
		t.Errorf("Expected 80000 net power, got %.2f", profile.NetBorrowingPower)
	}
}

func TestAssess_OverLeveraged(t *testing.T) {
	// Scenario: Good Score (Limit 65,000), but Debt = 50,000 ( > 70%)
	// Telco=300 (210), Util=300 (90) -> Score 300+300 = 600. Limit = 60,000.

	scoreEngine := &credit.ScoreEngine{
		Telecom:   &MockProvider{val: 300},
		Utilities: &MockProvider{val: 300},
		Audit:     nil,
	}

	// Limit is 60,000. 70% is 42,000.
	// Debt is 50,000. Should be OVER_LEVERAGED.

	aggregator := &RiskAggregator{
		ScoreEngine: scoreEngine,
		DebtRepo:    &MockDebtRepo{exposure: 50000},
	}

	profile, err := aggregator.Assess(context.Background(), "sub-123")
	if err != nil {
		t.Fatalf("Assess failed: %v", err)
	}

	if profile.RiskTier != "OVER_LEVERAGED" {
		t.Errorf("Expected OVER_LEVERAGED, got %s", profile.RiskTier)
	}
	if profile.NetBorrowingPower != 10000 { // 60,000 - 50,000
		t.Errorf("Expected 10000 net power, got %.2f", profile.NetBorrowingPower)
	}
}
