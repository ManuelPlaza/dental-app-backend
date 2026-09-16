package services

import (
	"errors"

	"dental-app/internal/core/domain"
)

// Generic, non-revealing message for rules 2 and 3: we must not disclose the
// exact "novedad" (loss, theft, impersonation, death) to the frontend.
const identityGenericRejection = "No fue posible validar el documento ingresado"

// Specific message for rule 4 (document not found).
const identityNotFoundRejection = "No se encontró el documento ingresado"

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
