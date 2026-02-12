package risk

import (
	"context"
	"time"
)

// RiskAlert represents a potential Operational Risk event (Basel III)
type RiskAlert struct {
	BankID              string    `json:"bank_id"`
	VelocityPerMin      int       `json:"velocity_per_min"`
	GeoConcentration    string    `json:"geo_concentration"`     // LOW, MEDIUM, HIGH
	ProjectedLossAmount float64   `json:"projected_loss_amount"` // Operational Risk Capital Charge
	AlertLevel          string    `json:"alert_level"`           // GREEN, AMBER, RED
	Timestamp           time.Time `json:"timestamp"`
}

type FraudMonitor struct {
	// In-memory counters for MVP (Use Redis in prod)
	requestCounts map[string]int
	lastReset     time.Time
}

func NewFraudMonitor() *FraudMonitor {
	return &FraudMonitor{
		requestCounts: make(map[string]int),
		lastReset:     time.Now(),
	}
}

// AssessOperationalRisk calculates the "Risk Weighted Asset" (RWA) equivalent for fraud exposure
// Logic based on NBE Directive SBB/95/2025 (Operational Risk Management)
func (f *FraudMonitor) AssessOperationalRisk(ctx context.Context, bankID string, amount float64) (*RiskAlert, error) {
	// Simple sliding window reset
	if time.Since(f.lastReset) > time.Minute {
		f.requestCounts = make(map[string]int)
		f.lastReset = time.Now()
	}
	f.requestCounts[bankID]++
	velocity := f.requestCounts[bankID]

	alert := &RiskAlert{
		BankID:         bankID,
		VelocityPerMin: velocity,
		Timestamp:      time.Now(),
	}

	// 1. Calculate Probability of Internal Fraud / System Failure
	probability := 0.01 // Baseline
	if velocity > 10 {
		probability = 0.5
		alert.GeoConcentration = "MEDIUM"
	}
	if velocity > 50 {
		probability = 0.9
		alert.GeoConcentration = "HIGH"
	}

	// 2. Calculate Projected Loss (Impact * Probability)
	// Basel III Basic Indicator Approach (Gross Income * Alpha) -> simplified here to Transaction Volume
	alert.ProjectedLossAmount = amount * probability

	// 3. Set Alert Level
	if alert.ProjectedLossAmount > 50000 {
		alert.AlertLevel = "RED"
	} else if alert.ProjectedLossAmount > 10000 {
		alert.AlertLevel = "AMBER"
	} else {
		alert.AlertLevel = "GREEN"
	}

	return alert, nil
}
