package domain

import "time"

// Identity document types accepted by the booking form.
const (
	DocumentTypeCC  = "CC"  // Cédula de ciudadanía
	DocumentTypePPT = "PPT" // Permiso por Protección Temporal
)

// Normalized document statuses derived from Verifik's response. They let the
// appointment use case apply its rules without knowing Verifik's raw payload.
const (
	DocStatusValid    = "VALID"     // Document is current and its holder is alive.
	DocStatusNotFound = "NOT_FOUND" // Verifik returned 404: the document does not exist.

	// Cancellation "novedades" that must block the appointment (rule 3).
	DocStatusCancelledLoss          = "CANCELLED_LOSS"          // pérdida / extravío
	DocStatusCancelledTheft         = "CANCELLED_THEFT"         // robo / hurto
	DocStatusCancelledImpersonation = "CANCELLED_IMPERSONATION" // suplantación
	DocStatusCancelledDeath         = "CANCELLED_DEATH"         // cancelada por muerte
)

// IdentityVerificationResult is the domain-facing outcome of an identity check.
// It intentionally exposes only what the appointment use case needs — never the
// full name Verifik returns, because we already have the patient's name from the form.
type IdentityVerificationResult struct {
	IsValid          bool      // Document exists, is current and not flagged.
	IsAlive          bool      // Holder is alive (Registraduría "vigente", not cancelled by death).
	DocumentStatus   string    // Normalized status (see DocStatus* constants).
	VerifiedAt       time.Time // When the verification was performed (UTC).
	VerifikRequestID string    // Verifik request/transaction id, for auditing.
	CreditsCharged   float64   // Credits Verifik charged for this query (0.3–2).
}

// IsCancelled reports whether the document carries a cancellation "novedad"
// (loss, theft, impersonation or death) that must block the appointment (rule 3).
func (r IdentityVerificationResult) IsCancelled() bool {
	switch r.DocumentStatus {
	case DocStatusCancelledLoss, DocStatusCancelledTheft,
		DocStatusCancelledImpersonation, DocStatusCancelledDeath:
		return true
	default:
		return false
	}
}
