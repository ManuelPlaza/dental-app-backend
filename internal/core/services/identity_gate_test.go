package services

import (
	"errors"
	"testing"

	"dental-app/internal/core/domain"
)

// Test_identityGate covers the five appointment identity rules end-to-end at the
// decision layer: allow when valid & alive, reject on not-alive / cancellation /
// not-found, and allow (create the appointment) on a technical failure.
func Test_identityGate(t *testing.T) {
	tests := []struct {
		name       string
		result     domain.IdentityVerificationResult
		verifyErr  error
		wantReject bool
		wantMsg    string // expected user-facing message when rejected
	}{
		{
			name:       "rule 1: valid and alive -> allow",
			result:     domain.IdentityVerificationResult{IsValid: true, IsAlive: true, DocumentStatus: domain.DocStatusValid},
			verifyErr:  nil,
			wantReject: false,
		},
		{
			name:       "rule 2: isAlive false -> reject (generic)",
			result:     domain.IdentityVerificationResult{IsValid: false, IsAlive: false, DocumentStatus: domain.DocStatusValid},
			verifyErr:  nil,
			wantReject: true,
			wantMsg:    identityGenericRejection,
		},
		{
			name:       "rule 3: cancellation novedad -> reject (generic, no detail leaked)",
			result:     domain.IdentityVerificationResult{IsValid: false, IsAlive: true, DocumentStatus: domain.DocStatusCancelledImpersonation},
			verifyErr:  nil,
			wantReject: true,
			wantMsg:    identityGenericRejection,
		},
		{
			name:       "rule 4: not found (404) -> reject (specific message)",
			result:     domain.IdentityVerificationResult{IsValid: false, IsAlive: false, DocumentStatus: domain.DocStatusNotFound},
			verifyErr:  nil,
			wantReject: true,
			wantMsg:    identityNotFoundRejection,
		},
		{
			name:       "rule 5: technical failure -> allow (appointment is still created)",
			result:     domain.IdentityVerificationResult{}, // zero value, ignored when verifyErr != nil
			verifyErr:  errors.New("verifik: request failed: timeout"),
			wantReject: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := identityGate(tc.result, tc.verifyErr)

			if tc.wantReject {
				if err == nil {
					t.Fatalf("expected rejection, got nil (appointment would be created)")
				}
				if tc.wantMsg != "" && err.Error() != tc.wantMsg {
					t.Fatalf("unexpected message:\n got: %q\nwant: %q", err.Error(), tc.wantMsg)
				}
			} else if err != nil {
				t.Fatalf("expected the appointment to be allowed, got rejection: %v", err)
			}
		})
	}
}

// Test_identityGate_rule4_takesPrecedence ensures a not-found result yields the
// specific "no encontrado" message even though IsAlive is also false.
func Test_identityGate_rule4_takesPrecedence(t *testing.T) {
	res := domain.IdentityVerificationResult{DocumentStatus: domain.DocStatusNotFound, IsAlive: false}
	err := identityGate(res, nil)
	if err == nil || err.Error() != identityNotFoundRejection {
		t.Fatalf("expected %q, got %v", identityNotFoundRejection, err)
	}
}
