package ports

import (
	"context"
	"time"

	"dental-app/internal/core/domain"
)

// IdentityVerifier is a driven port: it verifies a citizen's identity document
// against an external authority (Verifik). The returned error represents ONLY a
// technical failure (timeout, 5xx, connection refused, misconfiguration) — rule 5.
// Business outcomes such as "not found", "not alive" or "cancelled" are valid
// results, not errors, and are carried inside IdentityVerificationResult.
type IdentityVerifier interface {
	VerifyIdentity(ctx context.Context, documentType, documentNumber string) (domain.IdentityVerificationResult, error)
}

// IdentityVerificationRepository caches verification results to avoid re-charging
// Verifik credits when the same document is retried within the freshness window.
type IdentityVerificationRepository interface {
	// FindFresh returns a non-expired cached result, or (nil, nil) when there is none.
	FindFresh(documentNumber string) (*domain.IdentityVerificationResult, error)
	// Save upserts a result with a freshness window (TTL).
	Save(documentNumber string, result domain.IdentityVerificationResult, ttl time.Duration) error
}
