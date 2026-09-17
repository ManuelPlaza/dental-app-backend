package services

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"dental-app/internal/core/domain"
	"dental-app/internal/core/ports"
)

// Generic, non-revealing message for rules 2 and 3: we must not disclose the
// exact "novedad" (loss, theft, impersonation, death) to the frontend.
const identityGenericRejection = "No fue posible validar el documento ingresado"

// Specific message for rule 4 (document not found).
const identityNotFoundRejection = "No se encontró el documento ingresado"

// checkIdentity runs the Verifik verification for a document and applies the
// business rules. It returns a user-facing rejection error when the identity is
// definitively invalid (rules 2-4: deceased, cancellation novedad, not found),
// or nil to allow — both when the document is valid (rule 1) and when Verifik
// fails technically or has no credits (rule 5, logged for audit). A nil verifier
// disables the check.
func checkIdentity(verifier ports.IdentityVerifier, documentType, documentNumber string) (domain.IdentityVerificationResult, error) {
	var zero domain.IdentityVerificationResult
	if verifier == nil {
		return zero, nil
	}

	docType := strings.ToUpper(strings.TrimSpace(documentType))
	if docType == "" {
		docType = domain.DocumentTypeCC
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	result, verifyErr := verifier.VerifyIdentity(ctx, docType, documentNumber)
	if verifyErr != nil {
		// Rule 5: technical failure (including no credits) → allow, log the incident
		// (document, error, timestamp) for later audit. Zero result → caller persists nothing.
		log.Printf("[identity] technical failure — allowed WITHOUT verification | doc=%s type=%s ts=%s err=%v",
			documentNumber, docType, time.Now().UTC().Format(time.RFC3339), verifyErr)
		return zero, nil
	}

	if rejectErr := identityGate(result, nil); rejectErr != nil {
		// Rules 2-4: log the internal detail; the caller returns only the generic message.
		log.Printf("[identity] rejected | doc=%s status=%s alive=%v valid=%v reqID=%s credits=%.2f",
			documentNumber, result.DocumentStatus, result.IsAlive, result.IsValid, result.VerifikRequestID, result.CreditsCharged)
		return result, rejectErr
	}

	return result, nil // Rule 1: valid and alive.
}

// identityDeceasedNote is the (derived) note persisted on a patient marked as
// deceased. Verifik's /v2/co/cedula endpoint only signals isAlive=false; it does
// not return Registraduría's literal wording, so this note is our interpretation.
const identityDeceasedNote = "Fallecido — verificación Verifik (documento no vigente, alive=false)"

// identityGate applies the appointment identity rules and returns the user-facing
// rejection error, or nil to allow creation.
//
//	verifyErr != nil  → rule 5: technical failure → allow (never block on our side).
//	otherwise         → rules 1-4 evaluated from the result.
func identityGate(result domain.IdentityVerificationResult, verifyErr error) error {
	if verifyErr != nil {
		return nil // Rule 5: technical failure → allow the appointment.
	}
	return identityDecision(result)
}

// identityDecision evaluates rules 1-4 on a valid (non-error) Verifik result.
func identityDecision(result domain.IdentityVerificationResult) error {
	switch {
	case result.DocumentStatus == domain.DocStatusNotFound:
		return errors.New(identityNotFoundRejection) // Rule 4
	case !result.IsAlive:
		return errors.New(identityGenericRejection) // Rule 2 (possible impersonation of a deceased person)
	case result.IsCancelled():
		return errors.New(identityGenericRejection) // Rule 3 (loss / theft / impersonation)
	case result.IsValid:
		return nil // Rule 1: current and alive → allow
	default:
		return errors.New(identityGenericRejection) // Any other non-valid outcome → reject
	}
}
