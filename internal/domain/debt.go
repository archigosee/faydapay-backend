package domain

import (
	"context"
	"time"
)

// ExternalDebt represents a loan held by a user at ANOTHER bank.
// This is the "Systemic Risk" view required by NBE.
type ExternalDebt struct {
	ID         string    `json:"id"`
	FaydaSub   string    `json:"fayda_sub"`
	BankID     string    `json:"bank_id"` // e.g., "CBE", "DASHEN"
	Amount     float64   `json:"amount"`
	Status     string    `json:"status"` // ACTIVE, SETTLED, DEFAULTED
	ReportedAt time.Time `json:"reported_at"`
}

type DebtRepository interface {
	// ReportDebt allows a bank to push a loan record to us
	ReportDebt(ctx context.Context, debt *ExternalDebt) error

	// GetDebtsByFaydaSub returns all known debts for a citizen
	GetDebtsByFaydaSub(ctx context.Context, sub string) ([]ExternalDebt, error)

	// GetTotalExposure calculates the sum of all ACTIVE debts
	GetTotalExposure(ctx context.Context, sub string) (float64, error)
}
