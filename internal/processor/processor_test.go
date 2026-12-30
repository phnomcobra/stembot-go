package processor

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/cryptoutil"
	"github.com/phnomcobra/stembot-go/internal/models"
) // setupIsolatedAgent chdirs into a fresh temp directory so the file-backed
// kvstore/keys/peers singletons don't pollute (or get polluted by) the repo
// or other tests, then returns the agent's master key via an isolated
// KeyManager seeded with an auto key.
func setupIsolatedAgent(t *testing.T) (keyuuid string, key [32]byte) {
	t.Helper()
	t.Chdir(t.TempDir())

	km, err := cryptoutil.GlobalKeyManager()
	if err != nil {
		t.Fatalf("GlobalKeyManager: %v", err)
	}
	metadata, err := km.Describe()
	if err != nil || len(metadata) == 0 {
		t.Fatalf("expected a seeded auto key, got %v err=%v", metadata, err)
	}
	keyuuid = metadata[0].Objuuid
	key, err = km.DecryptKey(keyuuid)
	if err != nil {
		t.Fatalf("DecryptKey: %v", err)
	}
	return keyuuid, key
}

func encryptedRequest(t *testing.T, key [32]byte, keyuuid string, plaintext []byte) *http.Request {
	t.Helper()
	nonceArr, tag, ct, err := cryptoutil.Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/control", bytes.NewReader(ct))
	req.Header.Set("Nonce", hex.EncodeToString(nonceArr[:]))
	req.Header.Set("Tag", hex.EncodeToString(tag))
	req.Header.Set("Key-UUID", keyuuid)
	return req
}

func decryptResponse(t *testing.T, key [32]byte, resp *http.Response) []byte {
	t.Helper()
	nonceBytes, err := hex.DecodeString(resp.Header.Get("Nonce"))
	if err != nil {
		t.Fatalf("decode nonce: %v", err)
	}
	tagBytes, err := hex.DecodeString(resp.Header.Get("Tag"))
	if err != nil {
		t.Fatalf("decode tag: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	plain, err := cryptoutil.Decrypt(key, nonceBytes, tagBytes, body)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	return plain
}

func TestControlHandlerGetConfigRoundTrip(t *testing.T) {
	keyuuid, key := setupIsolatedAgent(t)

	plaintext, err := models.MarshalControlForm(models.GetConfig{})
	if err != nil {
		t.Fatalf("MarshalControlForm: %v", err)
	}
	req := encryptedRequest(t, key, keyuuid, plaintext)
	rec := httptest.NewRecorder()
	ControlHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	plain := decryptResponse(t, key, rec.Result())
	form, err := models.UnmarshalControlForm(plain)
	if err != nil {
		t.Fatalf("UnmarshalControlForm: %v", err)
	}
	cfg, ok := form.(models.GetConfig)
	if !ok {
		t.Fatalf("expected GetConfig, got %T", form)
	}
	var decoded map[string]any
	if err := json.Unmarshal(cfg.Config, &decoded); err != nil {
		t.Fatalf("config not valid JSON: %v", err)
	}
	if _, ok := decoded["agtuuid"]; !ok {
		t.Fatalf("expected agtuuid in config, got %v", decoded)
	}
}

func TestControlHandlerRejectsReplayedNonce(t *testing.T) {
	keyuuid, key := setupIsolatedAgent(t)

	plaintext, err := models.MarshalControlForm(models.GetConfig{})
	if err != nil {
		t.Fatalf("MarshalControlForm: %v", err)
	}
	nonceArr, tag, ct, err := cryptoutil.Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	send := func() int {
		req := httptest.NewRequest(http.MethodPost, "/control", bytes.NewReader(ct))
		req.Header.Set("Nonce", hex.EncodeToString(nonceArr[:]))
		req.Header.Set("Tag", hex.EncodeToString(tag))
		req.Header.Set("Key-UUID", keyuuid)
		rec := httptest.NewRecorder()
		ControlHandler(rec, req)
		return rec.Code
	}

	if code := send(); code != http.StatusOK {
		t.Fatalf("expected first request to succeed, got %d", code)
	}
	if code := send(); code != http.StatusConflict {
		t.Fatalf("expected replayed nonce to be rejected with 409, got %d", code)
	}
}

func TestMpiHandlerPingRoundTrip(t *testing.T) {
	keyuuid, key := setupIsolatedAgent(t)

	plaintext, err := models.MarshalNetworkMessage(models.Ping{Src: "remote-agent"})
	if err != nil {
		t.Fatalf("MarshalNetworkMessage: %v", err)
	}
	nonceArr, tag, ct, err := cryptoutil.Encrypt(key, plaintext)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mpi", bytes.NewReader(ct))
	req.Header.Set("Nonce", hex.EncodeToString(nonceArr[:]))
	req.Header.Set("Tag", hex.EncodeToString(tag))
	req.Header.Set("Key-UUID", keyuuid)
	rec := httptest.NewRecorder()
	MpiHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	plain := decryptResponse(t, key, rec.Result())
	resp, err := models.UnmarshalNetworkMessage(plain)
	if err != nil {
		t.Fatalf("UnmarshalNetworkMessage: %v", err)
	}
	ack, ok := resp.(models.Acknowledgement)
	if !ok {
		t.Fatalf("expected Acknowledgement, got %T", resp)
	}
	if ack.AckType != "ping" {
		t.Fatalf("expected ack_type=ping, got %s", ack.AckType)
	}
}

func TestCreateAndCheckTicket(t *testing.T) {
	_, _ = setupIsolatedAgent(t)

	ticket := models.NewControlFormTicket(models.GetConfig{})
	ticket.Dst = config.Get().Agtuuid

	created := CreateFormTicket(ticket)
	if created.Tckuuid != ticket.Tckuuid {
		t.Fatalf("expected tckuuid to be preserved")
	}

	checkForm := models.CheckTicket{Tckuuid: ticket.Tckuuid}
	result := ProcessControlForm(checkForm)
	check, ok := result.(models.CheckTicket)
	if !ok {
		t.Fatalf("expected CheckTicket, got %T", result)
	}
	if check.CreateTime == nil {
		t.Fatalf("expected create_time to be populated")
	}
	if check.ServiceTime == nil {
		t.Fatalf("expected service_time to be populated (ticket to self should self-service immediately)")
	}
}
