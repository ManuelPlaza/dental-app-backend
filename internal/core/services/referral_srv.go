package services

import (
	"dental-app/internal/core/domain"
	"dental-app/internal/core/ports"
)

type referralService struct {
	repo ports.ReferralGraphRepository
}

func NewReferralService(repo ports.ReferralGraphRepository) ports.ReferralService {
	return &referralService{repo: repo}
}

func (s *referralService) TopReferrers(limit int) ([]domain.TopReferrer, error) {
	if limit <= 0 {
		limit = 10
	}
	return s.repo.TopReferrers(limit)
}

// Ambassadors aplica límites de seguridad antes de tocar el grafo:
// un `depth` muy grande haría el traversal costoso, así que se topa en 6.
func (s *referralService) Ambassadors(depth, limit int) ([]domain.Ambassador, error) {
	if depth <= 0 {
		depth = 5 // profundidad por defecto: cubre la mayoría de redes reales
	}
	if depth > 6 {
		depth = 6 // tope duro: protege el rendimiento con redes grandes
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.ReferralNetwork(depth, limit)
}
