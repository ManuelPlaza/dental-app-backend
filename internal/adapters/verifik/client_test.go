package verifik

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"dental-app/internal/core/domain"
)

// newTestClient builds a Verifik client pointed at a test server.
func newTestClient(baseURL string) *client {
	return &client{
		token:      "test-token",
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 2 * time.Second},
	}
}

// alivePayload is a real Verifik response for a living holder. Note there is NO
// "isAlive" field, and "id"/"creditsCharged" live at the top level.
const alivePayload = `{
  "data": {
    "documentNumber": "1144176966", "documentType": "CC",
    "firstName": "MANUEL FERNANDO", "fullName": "MANUEL FERNANDO PLAZA REINA",
    "gender": "M", "lastName": "PLAZA REINA"
  },
  "signature": {"dateTime": "September 16, 2026 9:54 PM", "message": "Certified by Verifik.co"},
  "id": "89A0C", "charged": true, "creditsCharged": 0.3,
  "featureCode": "colombia_api_identity_lookup"
}`

// deceasedPayload is a real Verifik response for a deceased holder: "isAlive" is
// present and false.
const deceasedPayload = `{
  "data": {
    "documentNumber": "6324123", "documentType": "CC",
    "firstName": "REINALDO", "fullName": "REINALDO PLAZA DOMINGUEZ",
    "gender": "M", "isAlive": false, "lastName": "PLAZA DOMINGUEZ"
  },
  "signature": {"dateTime": "September 16, 2026 9:48 PM", "message": "Certified by Verifik.co"},
  "id": "C1NRT", "charged": true, "creditsCharged": 0.3,
  "featureCode": "colombia_api_identity_lookup"
}`

func TestVerifyIdentity_ValidAndAlive(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(alivePayload))
	}))
	defer srv.Close()

	res, err := newTestClient(srv.URL).VerifyIdentity(context.Background(), domain.DocumentTypeCC, "1144176966")
	if err != nil {
		t.Fatalf("unexpected technical error: %v", err)
	}
	// The critical case: a living holder has NO isAlive field and must NOT be
	// misread as deceased.
	if !res.IsAlive || !res.IsValid {
		t.Fatalf("expected valid & alive (isAlive absent => alive), got %+v", res)
	}
	if res.DocumentStatus != domain.DocStatusValid {
		t.Fatalf("expected status VALID, got %q", res.DocumentStatus)
	}
	if res.VerifikRequestID != "89A0C" || res.CreditsCharged != 0.3 {
		t.Fatalf("expected top-level id/credits mapped, got id=%q credits=%v", res.VerifikRequestID, res.CreditsCharged)
	}
}

func TestVerifyIdentity_Deceased(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(deceasedPayload))
	}))
	defer srv.Close()

	res, err := newTestClient(srv.URL).VerifyIdentity(context.Background(), domain.DocumentTypeCC, "6324123")
	if err != nil {
		t.Fatalf("unexpected technical error: %v", err)
	}
	if res.IsValid || res.IsAlive {
		t.Fatalf("expected not valid & not alive, got %+v", res)
	}
	if res.DocumentStatus != domain.DocStatusCancelledDeath {
		t.Fatalf("expected CANCELLED_DEATH status for audit, got %q", res.DocumentStatus)
	}
	if res.VerifikRequestID != "C1NRT" {
		t.Fatalf("expected top-level id mapped, got %q", res.VerifikRequestID)
	}
}

func TestVerifyIdentity_Cancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"isAlive":true,"novedad":"CANCELADA POR SUPLANTACION"}}`))
	}))
	defer srv.Close()

	res, err := newTestClient(srv.URL).VerifyIdentity(context.Background(), domain.DocumentTypeCC, "123")
	if err != nil {
		t.Fatalf("unexpected technical error: %v", err)
	}
	if res.IsValid {
		t.Fatalf("expected not valid for cancellation, got %+v", res)
	}
	if !res.IsCancelled() {
		t.Fatalf("expected IsCancelled() true, got status %q", res.DocumentStatus)
	}
}

func TestVerifyIdentity_NotFound_IsResultNotError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}))
	defer srv.Close()

	res, err := newTestClient(srv.URL).VerifyIdentity(context.Background(), domain.DocumentTypeCC, "000")
	if err != nil {
		t.Fatalf("404 must be a definitive result, not a technical error; got err=%v", err)
	}
	if res.DocumentStatus != domain.DocStatusNotFound {
		t.Fatalf("expected NOT_FOUND status, got %q", res.DocumentStatus)
	}
}

func TestVerifyIdentity_ServerError_IsTechnicalFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	_, err := newTestClient(srv.URL).VerifyIdentity(context.Background(), domain.DocumentTypeCC, "123")
	if err == nil {
		t.Fatalf("expected a technical error on 5xx so rule 5 (allow) applies")
	}
}

func TestVerifyIdentity_MissingToken_IsTechnicalFailure(t *testing.T) {
	c := &client{token: "", baseURL: defaultBaseURL, httpClient: &http.Client{Timeout: time.Second}}
	_, err := c.VerifyIdentity(context.Background(), domain.DocumentTypeCC, "123")
	if err == nil {
		t.Fatalf("missing token must surface as a technical error (rule 5)")
	}
}
