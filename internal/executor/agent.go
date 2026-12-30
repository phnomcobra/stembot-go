package executor

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/phnomcobra/stembot-go/internal/config"
	"github.com/phnomcobra/stembot-go/internal/cryptoutil"
	"github.com/phnomcobra/stembot-go/internal/models"
)

// AgentClient is an HTTP client for sending encrypted messages to a remote
// agent, mirroring stembot-rust's executor::agent::AgentClient.
//
// ## Wire format
//
//	POST {url}
//	Content-Type:   application/binary
//	Content-Length: <ciphertext byte length>
//	Nonce:          hex(16-byte AES-EAX nonce)
//	Tag:            hex(16-byte AES-EAX MAC tag)
//	Key-UUID:       <key UUID header>
//	Body:           AES-256-EAX ciphertext of the JSON payload
type AgentClient struct {
	URL        string
	keyuuid    string
	key        [32]byte
	useFixed   bool
	agtuuid    string
	httpClient *http.Client
}

// NewAgentClient creates a client that resolves the appropriate key for its
// destination at send time.
func NewAgentClient(url string) *AgentClient {
	cfg := config.Get()
	return &AgentClient{URL: url, agtuuid: cfg.Agtuuid, httpClient: &http.Client{Timeout: 30 * time.Second}}
}

// NewAgentClientWithCredentials creates a client with explicit credentials,
// bypassing key resolution (useful in tests).
func NewAgentClientWithCredentials(url string, key [32]byte, agtuuid string) *AgentClient {
	return &AgentClient{
		URL: url, keyuuid: "test-key-uuid", key: key, useFixed: true,
		agtuuid: agtuuid, httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *AgentClient) credentials() (string, [32]byte, error) {
	if c.useFixed {
		return c.keyuuid, c.key, nil
	}
	km, err := cryptoutil.GlobalKeyManager()
	if err != nil {
		return "", [32]byte{}, err
	}
	return km.ResolveForURL(c.URL, c.agtuuid)
}

func (c *AgentClient) send(plaintext []byte) ([]byte, error) {
	keyuuid, key, err := c.credentials()
	if err != nil {
		return nil, err
	}
	nonce, tag, ciphertext, err := cryptoutil.Encrypt(key, plaintext)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, c.URL, bytes.NewReader(ciphertext))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Nonce", hex.EncodeToString(nonce[:]))
	req.Header.Set("Tag", hex.EncodeToString(tag))
	req.Header.Set("Key-UUID", keyuuid)
	req.Header.Set("Content-Type", "application/binary")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized && !c.useFixed {
		if km, err := cryptoutil.GlobalKeyManager(); err == nil {
			_ = km.DeleteDistKey(keyuuid)
		}
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("executor: request to %s failed with status %d", c.URL, resp.StatusCode)
	}

	respNonce, err := hex.DecodeString(resp.Header.Get("Nonce"))
	if err != nil || len(respNonce) == 0 {
		return nil, fmt.Errorf("executor: response missing or invalid Nonce header")
	}
	respTag, err := hex.DecodeString(resp.Header.Get("Tag"))
	if err != nil || len(respTag) == 0 {
		return nil, fmt.Errorf("executor: response missing or invalid Tag header")
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return cryptoutil.Decrypt(key, respNonce, respTag, body)
}

// SendControlForm sends a control form and returns the typed response.
func (c *AgentClient) SendControlForm(form models.ControlForm) (models.ControlForm, error) {
	plaintext, err := models.MarshalControlForm(form)
	if err != nil {
		return nil, err
	}
	plain, err := c.send(plaintext)
	if err != nil {
		return nil, err
	}
	return models.UnmarshalControlForm(plain)
}

// SendTicket sends a control form ticket and returns the typed response.
func (c *AgentClient) SendTicket(ticket models.ControlFormTicket) (models.ControlFormTicket, error) {
	plaintext, err := json.Marshal(ticket)
	if err != nil {
		return models.ControlFormTicket{}, err
	}
	plain, err := c.send(plaintext)
	if err != nil {
		return models.ControlFormTicket{}, err
	}
	var out models.ControlFormTicket
	if err := json.Unmarshal(plain, &out); err != nil {
		return models.ControlFormTicket{}, err
	}
	return out, nil
}

// SendNetworkMessage sends a network message (with isrc set to this agent's
// UUID) and returns the typed response.
func (c *AgentClient) SendNetworkMessage(msg models.NetworkMessage) (models.NetworkMessage, error) {
	msg = models.NetworkMessageWithIsrc(msg, c.agtuuid)
	plaintext, err := models.MarshalNetworkMessage(msg)
	if err != nil {
		return nil, err
	}
	plain, err := c.send(plaintext)
	if err != nil {
		return nil, err
	}
	return models.UnmarshalNetworkMessage(plain)
}
