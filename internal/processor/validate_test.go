package processor

import (
	"net/http/httptest"
	"testing"
)

func TestValidateControlFormFieldsRejectsMissingRequired(t *testing.T) {
	if err := validateControlFormFields("create_peer", []byte(`{"type":"create_peer"}`)); err == nil {
		t.Fatalf("expected validation error for missing agtuuid")
	}
	if err := validateControlFormFields("create_peer", []byte(`{"type":"create_peer","agtuuid":"a1"}`)); err != nil {
		t.Fatalf("expected no validation error, got %v", err)
	}
}

func TestValidateControlFormFieldsIgnoresUnvalidatedTypes(t *testing.T) {
	if err := validateControlFormFields("get_config", []byte(`{"type":"get_config"}`)); err != nil {
		t.Fatalf("expected no validation error for get_config, got %v", err)
	}
}

func TestControlHandlerRejectsMissingRequiredField(t *testing.T) {
	keyuuid, key := setupIsolatedAgent(t)

	plaintext := []byte(`{"type":"create_peer"}`)
	req := encryptedRequest(t, key, keyuuid, plaintext)
	rec := httptest.NewRecorder()
	ControlHandler(rec, req)

	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
