package repository

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"dental-app/internal/core/domain"
	"dental-app/internal/core/ports"
)

const identityVerificationsTable = `"IdentityVerifications"`

// identityVerificationRow is the persistence shape of a cached verification.
type identityVerificationRow struct {
	ID               uint      `gorm:"column:id;primaryKey"`
	DocumentNumber   string    `gorm:"column:document_number"`
	IsValid          bool      `gorm:"column:is_valid"`
	IsAlive          bool      `gorm:"column:is_alive"`
	DocumentStatus   string    `gorm:"column:document_status"`
	VerifikRequestID string    `gorm:"column:verifik_request_id"`
	CreditsCharged   float64   `gorm:"column:credits_charged"`
	VerifiedAt       time.Time `gorm:"column:verified_at"`
	ExpiresAt        time.Time `gorm:"column:expires_at"`
}

type gormIdentityVerificationRepo struct {
	db *gorm.DB
}

func NewGormIdentityVerificationRepo(db *gorm.DB) ports.IdentityVerificationRepository {
	return &gormIdentityVerificationRepo{db: db}
}

// FindFresh returns the most recent non-expired cached result for the document,
// or (nil, nil) when there is none.
func (r *gormIdentityVerificationRepo) FindFresh(documentNumber string) (*domain.IdentityVerificationResult, error) {
	var row identityVerificationRow
	err := r.db.Table(identityVerificationsTable).
		Where("document_number = ? AND expires_at > ?", documentNumber, time.Now().UTC()).
		Order("verified_at DESC").
		First(&row).Error

	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &domain.IdentityVerificationResult{
		IsValid:          row.IsValid,
		IsAlive:          row.IsAlive,
		DocumentStatus:   row.DocumentStatus,
		VerifiedAt:       row.VerifiedAt,
		VerifikRequestID: row.VerifikRequestID,
		CreditsCharged:   row.CreditsCharged,
	}, nil
}

// Save upserts the cached result keyed by document_number, refreshing its TTL.
func (r *gormIdentityVerificationRepo) Save(documentNumber string, result domain.IdentityVerificationResult, ttl time.Duration) error {
	now := time.Now().UTC()
	verifiedAt := result.VerifiedAt
	if verifiedAt.IsZero() {
		verifiedAt = now
	}

	row := identityVerificationRow{
		DocumentNumber:   documentNumber,
		IsValid:          result.IsValid,
		IsAlive:          result.IsAlive,
		DocumentStatus:   result.DocumentStatus,
		VerifikRequestID: result.VerifikRequestID,
		CreditsCharged:   result.CreditsCharged,
		VerifiedAt:       verifiedAt,
		ExpiresAt:        now.Add(ttl),
	}

	return r.db.Table(identityVerificationsTable).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "document_number"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"is_valid", "is_alive", "document_status",
				"verifik_request_id", "credits_charged", "verified_at", "expires_at",
			}),
		}).
		Create(&row).Error
}
