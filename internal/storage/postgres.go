package storage

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	"github.com/archigosee/faydapay-backend/internal/domain"
	_ "github.com/lib/pq" // Postgres driver
)

// PostgresRepo implements domain.UserRepository
type PostgresRepo struct {
	db *sql.DB
}

// NewPostgresRepo creates a new PostgreSQL repository
func NewPostgresRepo(connStr string) (*PostgresRepo, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// Verify connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &PostgresRepo{db: db}, nil
}

// Create persists a new user record
// Compliance: Adheres to data minimization; stores only essential attributes
func (r *PostgresRepo) Create(ctx context.Context, u *domain.User) error {
	query := `INSERT INTO users (id, fayda_sub, full_name, verified_at) 
              VALUES ($1, $2, $3, $4)`

	_, err := r.db.ExecContext(ctx, query, u.ID, u.FaydaSub, u.FullName, u.VerifiedAt)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	// Compliance: Regulatory audit trail (Article 50)
	log.Printf("[AUDIT] User Created: %s (Sub: %s) at %s", u.ID, u.FaydaSub, u.VerifiedAt)
	return nil
}

// GetByFaydaSub retrieves a user by their unique Fayda Subject ID
func (r *PostgresRepo) GetByFaydaSub(ctx context.Context, sub string) (*domain.User, error) {
	var u domain.User
	query := `SELECT id, fayda_sub, full_name, verified_at FROM users WHERE fayda_sub = $1`

	err := r.db.QueryRowContext(ctx, query, sub).Scan(&u.ID, &u.FaydaSub, &u.FullName, &u.VerifiedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil // Not found is not an error in this context
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	// Compliance: Regulatory audit trail (Article 50)
	log.Printf("[AUDIT] User Accessed: %s for Verification", u.ID)
	return &u, nil
}
