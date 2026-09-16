package verifik

import (
	"context"
	"log"
	"time"

	"dental-app/internal/core/domain"
	"dental-app/internal/core/ports"
)

type cachedVerifier struct {
	inner ports.IdentityVerifier
	repo  ports.IdentityVerificationRepository
	ttl   time.Duration
}

// NewCachedVerifier wraps a verifier with a persistent cache keyed by document
// number, so retries for the same document within ttl do not re-charge Verifik.
// If repo is nil the inner verifier is returned unchanged.
func NewCachedVerifier(inner ports.IdentityVerifier, repo ports.IdentityVerificationRepository, ttl time.Duration) ports.IdentityVerifier {
	if repo == nil {
		return inner
	}
	return &cachedVerifier{inner: inner, repo: repo, ttl: ttl}
}

func (c *cachedVerifier) VerifyIdentity(ctx context.Context, documentType, documentNumber string) (domain.IdentityVerificationResult, error) {
	if cached, err := c.repo.FindFresh(documentNumber); err == nil && cached != nil {
		return *cached, nil
	}

	result, err := c.inner.VerifyIdentity(ctx, documentType, documentNumber)
	if err != nil {
		// Never cache technical failures (rule 5): a transient 5xx must not
		// poison the cache and must be retryable.
		return result, err
	}

	if saveErr := c.repo.Save(documentNumber, result, c.ttl); saveErr != nil {
		log.Printf("[verifik] cache save failed doc=%s: %v", documentNumber, saveErr)
	}
	return result, nil
}
