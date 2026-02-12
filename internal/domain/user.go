package domain

import (
	"context"
	"time"
)

// User represents a verified citizen entity
// Compliance: Enforces data minimization principles per Article 50 (Proclamation 1321/2024)
type User struct {
	ID         string    `json:"id"`        // System-internal UUID
	FaydaSub   string    `json:"fayda_sub"` // OIDC Subject Identifier (Persisted instead of raw National ID)
	FullName   string    `json:"full_name"`
	VerifiedAt time.Time `json:"verified_at"`
	DataState  string    `json:"data_state"` // ACTIVE, REDACTED, ARCHIVED
}

// UserRepository is the "Contract" for any database we use
type UserRepository interface {
	// Create persists a new verified user
	Create(ctx context.Context, user *User) error
	// GetByFaydaSub retrieves a user by their Fayda Subject ID
	GetByFaydaSub(ctx context.Context, sub string) (*User, error)
}

// DataProvider defines the interface for fetching alternative credit data
// Compliance: Abstracted to allow swapping Ethio-Telecom for other providers
type DataProvider interface {
	GetActivityHistory(ctx context.Context, sub string) (float64, error)
}
