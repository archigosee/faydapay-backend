package credit

import (
	"context"
	"testing"
)

// Define a "Test Provider" that gives us 100% control over the input data
type TestDataProvider struct {
	mockValue float64
}

func (m *TestDataProvider) GetActivityHistory(ctx context.Context, sub string) (float64, error) {
	return m.mockValue, nil
}

func TestCalculateScore(t *testing.T) {
	// Scenario: A user with "Good" telecom and utility usage
	mockTelco := &TestDataProvider{mockValue: 400}
	mockUtil := &TestDataProvider{mockValue: 200}

	engine := &ScoreEngine{
		Telecom:   mockTelco,
		Utilities: mockUtil,
		Audit:     nil, // No auditing in unit tests
	}

	// Run the calculation
	profile, err := engine.CalculateScore(context.Background(), "test-fayda-123")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	// 1. Validate the Algorithm Logic
	// (400 * 0.7) + (200 * 0.3) = 280 + 60 = 340
	// Base score 300 + 340 = 640
	expectedScore := 640
	if profile.Score != expectedScore {
		t.Errorf("Score mismatch! Expected %d, got %d", expectedScore, profile.Score)
	}

	// 2. Validate the Credit Limit (Score * 100)
	expectedLimit := 64000.0
	if profile.CreditLimit != expectedLimit {
		t.Errorf("Limit mismatch! Expected %f, got %f", expectedLimit, profile.CreditLimit)
	}
}
