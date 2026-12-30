package executor

import (
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/phnomcobra/stembot-go/internal/cryptoutil"
	"github.com/phnomcobra/stembot-go/internal/models"
)

func echoServer(t *testing.T, key [32]byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nonce, err := hex.DecodeString(r.Header.Get("Nonce"))
		if err != nil {
			t.Fatalf("bad nonce header: %v", err)
		}
		tag, err := hex.DecodeString(r.Header.Get("Tag"))
		if err != nil {
			t.Fatalf("bad tag header: %v", err)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		plain, err := cryptoutil.Decrypt(key, nonce, tag, body)
		if err != nil {
			t.Fatalf("decrypt: %v", err)
		}
		respNonce, respTag, ct, err := cryptoutil.Encrypt(key, plain)
		if err != nil {
			t.Fatalf("encrypt: %v", err)
		}
		w.Header().Set("Nonce", hex.EncodeToString(respNonce[:]))
		w.Header().Set("Tag", hex.EncodeToString(respTag))
		w.Write(ct)
	}))
}

func TestAgentClientSendControlFormRoundTrip(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i)
	}
	srv := echoServer(t, key)
	defer srv.Close()

	client := NewAgentClientWithCredentials(srv.URL, key, "local-agent")
	resp, err := client.SendControlForm(models.GetConfig{})
	if err != nil {
		t.Fatalf("SendControlForm: %v", err)
	}
	if resp.ControlFormType() != "get_config" {
		t.Fatalf("expected get_config, got %s", resp.ControlFormType())
	}
}

func TestAgentClientSendNetworkMessageSetsIsrc(t *testing.T) {
	var key [32]byte
	srv := echoServer(t, key)
	defer srv.Close()

	client := NewAgentClientWithCredentials(srv.URL, key, "local-agent")
	resp, err := client.SendNetworkMessage(models.Ping{Src: "x"})
	if err != nil {
		t.Fatalf("SendNetworkMessage: %v", err)
	}
	ping, ok := resp.(models.Ping)
	if !ok {
		t.Fatalf("expected Ping, got %T", resp)
	}
	if ping.Isrc == nil || *ping.Isrc != "local-agent" {
		t.Fatalf("expected isrc=local-agent, got %v", ping.Isrc)
	}
}
