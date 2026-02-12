package compliance

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/archigosee/faydapay-backend/internal/audit"
)

type DataJanitor struct {
	db    *sql.DB
	audit *audit.AuditLogger
}

func NewDataJanitor(db *sql.DB, audit *audit.AuditLogger) *DataJanitor {
	return &DataJanitor{
		db:    db,
		audit: audit,
	}
}

// StartScheduler runs the cleaner every 24 hours (simulated shorter for demo if needed)
func (j *DataJanitor) StartScheduler(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				j.RunTwoTierCleanup(ctx)
			}
		}
	}()
}

// RunTwoTierCleanup orchestrates the PDPP Art. 50 & NBE 1360/2025 compliance
func (j *DataJanitor) RunTwoTierCleanup(ctx context.Context) {
	log.Println("🧹 [JANITOR] Starting Compliance Cleanup...")

	// Tier 1: 5-Year Redaction (Hide PII, keep transaction hash)
	redactedCount, err := j.redactOldRecords(ctx)
	if err != nil {
		log.Printf("Error in Tier 1 Cleanup: %v", err)
	}

	// Tier 2: 10-Year Destruction (Hard delete / Cold Storage)
	purgedCount, err := j.purgeAncientRecords(ctx)
	if err != nil {
		log.Printf("Error in Tier 2 Cleanup: %v", err)
	}

	log.Printf("✅ [JANITOR] Cleanup Complete. Redacted: %d, Purged: %d", redactedCount, purgedCount)
}

func (j *DataJanitor) redactOldRecords(ctx context.Context) (int64, error) {
	// Logic: Find users inactive for 5 years
	query := `
		UPDATE users 
		SET full_name = 'REDACTED', data_state = 'REDACTED'
		WHERE verified_at < NOW() - INTERVAL '5 years' 
		AND data_state != 'REDACTED'
	`
	res, err := j.db.ExecContext(ctx, query)
	if err != nil {
		return 0, err
	}

	count, _ := res.RowsAffected()
	if count > 0 {
		j.audit.Log(ctx, "DATA_REDACTION", "SYSTEM", "BATCH_JOB", map[string]interface{}{"count": count}, nil)
	}
	return count, nil
}

func (j *DataJanitor) purgeAncientRecords(ctx context.Context) (int64, error) {
	// Logic: Hard delete users inactive for 10 years
	// In a real system, we'd archive the hash to verify audit trails before this delete.
	query := `
		DELETE FROM users 
		WHERE verified_at < NOW() - INTERVAL '10 years'
	`
	res, err := j.db.ExecContext(ctx, query)
	if err != nil {
		return 0, err
	}

	count, _ := res.RowsAffected()
	if count > 0 {
		j.audit.Log(ctx, "DATA_DESTRUCTION", "SYSTEM", "BATCH_JOB", map[string]interface{}{"count": count}, nil)
	}
	return count, nil
}
