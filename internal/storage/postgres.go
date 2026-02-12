package storage

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/archigosee/faydapay-backend/internal/audit"
	"github.com/archigosee/faydapay-backend/internal/domain"
	_ "github.com/lib/pq" // Postgres driver
)

// PostgresRepo implements domain.UserRepository
type PostgresRepo struct {
	db    *sql.DB
	audit *audit.AuditLogger
}

// NewPostgresRepo creates a new PostgreSQL repository
func NewPostgresRepo(connStr string, auditLogger *audit.AuditLogger) (*PostgresRepo, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// Verify connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Verify connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &PostgresRepo{db: db, audit: auditLogger}, nil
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
	if r.audit != nil {
		r.audit.Log(ctx, audit.UserCreated, u.FaydaSub, "SYSTEM", u, nil)
	}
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
	if r.audit != nil {
		r.audit.Log(ctx, audit.UserAccess, sub, "SYSTEM", nil, nil)
	}
	return &u, nil
}

// DebtRepository Implementation

func (r *PostgresRepo) ReportDebt(ctx context.Context, debt *domain.ExternalDebt) error {
	query := `INSERT INTO external_debts (id, fayda_sub, bank_id, amount, status, reported_at)
			  VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := r.db.ExecContext(ctx, query,
		debt.ID, debt.FaydaSub, debt.BankID, debt.Amount, debt.Status, debt.ReportedAt)

	if err != nil {
		return fmt.Errorf("failed to report debt: %w", err)
	}
	return nil
}

func (r *PostgresRepo) GetDebtsByFaydaSub(ctx context.Context, sub string) ([]domain.ExternalDebt, error) {
	query := `SELECT id, fayda_sub, bank_id, amount, status, reported_at 
			  FROM external_debts WHERE fayda_sub = $1`

	rows, err := r.db.QueryContext(ctx, query, sub)
	if err != nil {
		return nil, fmt.Errorf("failed to query debts: %w", err)
	}
	defer rows.Close()

	var debts []domain.ExternalDebt
	for rows.Next() {
		var d domain.ExternalDebt
		if err := rows.Scan(&d.ID, &d.FaydaSub, &d.BankID, &d.Amount, &d.Status, &d.ReportedAt); err != nil {
			return nil, err
		}
		debts = append(debts, d)
	}
	return debts, nil
}

func (r *PostgresRepo) GetTotalExposure(ctx context.Context, sub string) (float64, error) {
	var total float64
	// COALESCE handles null if no rows found
	query := `SELECT COALESCE(SUM(amount), 0) FROM external_debts 
			  WHERE fayda_sub = $1 AND status = 'ACTIVE'`

	err := r.db.QueryRowContext(ctx, query, sub).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("failed to calculate exposure: %w", err)
	}
	return total, nil
}
