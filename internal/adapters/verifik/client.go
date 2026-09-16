// Package verifik implements the IdentityVerifier port against Verifik's
// Colombian cédula endpoint (GET https://api.verifik.co/v2/co/cedula).
package verifik

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"dental-app/internal/core/domain"
	"dental-app/internal/core/ports"
)

const (
	defaultBaseURL = "https://api.verifik.co/v2/co/cedula"
	defaultTimeout = 5 * time.Second
)

type client struct {
	token      string
	baseURL    string
	httpClient *http.Client
}

// NewClient builds a Verifik-backed identity verifier. The HTTP timeout is
// explicit so a slow Verifik never blocks appointment creation: on timeout the
// port returns an error and the use case applies rule 5 (allow + log).
func NewClient() ports.IdentityVerifier {
	return &client{
		token:      os.Getenv("VERIFIK_API_TOKEN"),
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}
}

// verifikResponse mirrors the subset of Verifik's /v2/co/cedula payload we use.
// Confirmed against real responses (2026-09):
//   - "isAlive" is OMITTED for living holders and returned as false only for the
//     deceased, so it is a *bool: a nil (absent) value means the person is alive.
//   - The request id ("id") and "creditsCharged" live at the TOP level.
//   - documentStatus / novedad were NOT present in the observed payloads; they are
//     parsed defensively in case Verifik returns them for cancelled documents
//     (loss/theft/impersonation) — that branch is still unverified against a real case.
type verifikResponse struct {
	Data struct {
		IsAlive        *bool  `json:"isAlive"`
		DocumentStatus string `json:"documentStatus"`
		Novedad        string `json:"novedad"`
	} `json:"data"`
	ID             string  `json:"id"`
	CreditsCharged float64 `json:"creditsCharged"`
}

func (c *client) VerifyIdentity(ctx context.Context, documentType, documentNumber string) (domain.IdentityVerificationResult, error) {
	var zero domain.IdentityVerificationResult

	if c.token == "" {
		// Missing configuration is treated as a technical failure (rule 5):
		// the caller logs it and allows the appointment.
		return zero, fmt.Errorf("verifik: VERIFIK_API_TOKEN not configured")
	}

	q := url.Values{}
	q.Set("documentType", documentType)
	q.Set("documentNumber", documentNumber)
	endpoint := c.baseURL + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return zero, fmt.Errorf("verifik: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// Timeout, connection refused, DNS, etc. → rule 5.
		return zero, fmt.Errorf("verifik: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK:
		return parseOKResponse(body)
	case http.StatusNotFound:
		// Rule 4: a definitive Verifik result, NOT a technical failure.
		return domain.IdentityVerificationResult{
			IsValid:        false,
			IsAlive:        false,
			DocumentStatus: domain.DocStatusNotFound,
			VerifiedAt:     time.Now().UTC(),
		}, nil
	default:
		// 5xx, 401, 429, or anything else not covered by rules 1-4 → rule 5.
		return zero, fmt.Errorf("verifik: unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
}

// parseOKResponse maps a 200 payload into the domain result. A 200 body we
// cannot decode is treated as a technical failure (rule 5).
func parseOKResponse(body []byte) (domain.IdentityVerificationResult, error) {
	var raw verifikResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return domain.IdentityVerificationResult{}, fmt.Errorf("verifik: decode 200 body: %w", err)
	}

	// Verifik omits isAlive for living holders and returns false only for the
	// deceased, so an absent field means the person is alive.
	isAlive := true
	if raw.Data.IsAlive != nil {
		isAlive = *raw.Data.IsAlive
	}

	statusRaw := raw.Data.DocumentStatus
	if statusRaw == "" {
		statusRaw = raw.Data.Novedad
	}
	status := normalizeStatus(statusRaw)
	// If there is no explicit novedad but the holder is deceased, record it so the
	// audit log/cache carry a meaningful status (the decision still uses IsAlive).
	if status == domain.DocStatusValid && !isAlive {
		status = domain.DocStatusCancelledDeath
	}

	result := domain.IdentityVerificationResult{
		IsAlive:          isAlive,
		DocumentStatus:   status,
		VerifiedAt:       time.Now().UTC(),
		VerifikRequestID: raw.ID,
		CreditsCharged:   raw.CreditsCharged,
	}
	// A document is valid only when it is current (no cancellation novedad) and alive.
	result.IsValid = isAlive && status == domain.DocStatusValid
	return result, nil
}

// normalizeStatus maps Verifik's free-text status/novedad into a normalized
// constant by keyword. Matching is defensive because the exact Spanish strings
// Verifik returns should be confirmed against production responses.
func normalizeStatus(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == "":
		return domain.DocStatusValid
	case strings.Contains(s, "suplant"):
		return domain.DocStatusCancelledImpersonation
	case strings.Contains(s, "robo"), strings.Contains(s, "hurto"):
		return domain.DocStatusCancelledTheft
	case strings.Contains(s, "perdida"), strings.Contains(s, "pérdida"), strings.Contains(s, "extrav"):
		return domain.DocStatusCancelledLoss
	case strings.Contains(s, "muert"), strings.Contains(s, "fallec"):
		return domain.DocStatusCancelledDeath
	default:
		// "vigente" and any other non-cancellation status are treated as valid.
		return domain.DocStatusValid
	}
}
