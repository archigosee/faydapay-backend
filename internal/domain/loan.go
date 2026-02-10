package domain

import (
	"context"
	"time"
)

// LoanRequest represents a micro-loan request tied to a Fayda-verified user.
// Status transitions: PENDING → DISBURSED or REJECTED
type LoanRequest struct {
	ID        string    `json:"id"`
	FaydaSub  string    `json:"fayda_sub"`
	Amount    float64   `json:"amount"`
	Status    string    `json:"status"` // PENDING, DISBURSED, REJECTED
	CreatedAt time.Time `json:"created_at"`
}

// LoanRepository defines the persistence contract for loan operations.
type LoanRepository interface {
	CreateLoan(ctx context.Context, loan *LoanRequest) error
}
