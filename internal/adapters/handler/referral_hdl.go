package handler

import (
	"net/http"
	"strconv"

	"dental-app/internal/core/ports"

	"github.com/gin-gonic/gin"
)

type ReferralHandler struct {
	svc ports.ReferralService
}

func NewReferralHandler(svc ports.ReferralService) *ReferralHandler {
	return &ReferralHandler{svc: svc}
}

// TopReferrers maneja GET /api/v1/admin/referrals/top
func (h *ReferralHandler) TopReferrers(c *gin.Context) {
	limit := 10
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	referrers, err := h.svc.TopReferrers(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error obteniendo referidos"})
		return
	}
	c.JSON(http.StatusOK, referrers)
}

// Ambassadors maneja GET /api/v1/admin/referrals/network?depth=5&limit=10
// Retorna los embajadores por red completa (influencia real multinivel).
func (h *ReferralHandler) Ambassadors(c *gin.Context) {
	depth := 5
	if d := c.Query("depth"); d != "" {
		if n, err := strconv.Atoi(d); err == nil && n > 0 {
			depth = n
		}
	}
	limit := 10
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}

	ambassadors, err := h.svc.Ambassadors(depth, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "error obteniendo red de referidos"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ambassadors": ambassadors})
}
