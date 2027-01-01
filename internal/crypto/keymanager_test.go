package crypto

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/models"
)

func testManager(t *testing.T) *KeyManager {
	t.Helper()
	dsn := fmt.Sprintf("file:keys-%s?mode=memory&cache=shared", uuid.NewString())
	keys, err := dao.NewCollection[models.Key]("keys", dsn)
	if err != nil {
		t.Fatalf("NewCollection: %v", err)
	}
	return newKeyManagerWithCollection([32]byte{0x42, 0x42, 0x42, 0x42}, keys)
}

func TestUserKeyIsEncryptedAndResolvable(t *testing.T) {
	m := testManager(t)
	if err := m.CreateUserKey("shared-key", "shared-passphrase", "peer-a"); err != nil {
		t.Fatalf("CreateUserKey: %v", err)
	}
	got, err := m.ResolveKeyObjuuid("peer-a")
	if err != nil {
		t.Fatalf("ResolveKeyObjuuid: %v", err)
	}
	if got != "shared-key" {
		t.Fatalf("expected shared-key, got %q", got)
	}
	decrypted, err := m.DecryptKey("shared-key")
	if err != nil {
		t.Fatalf("DecryptKey: %v", err)
	}
	want := DeriveUserKey("shared-passphrase", "shared-key")
	if decrypted != want {
		t.Fatalf("decrypted key mismatch")
	}
}

func TestAutoKeysDistributeAndImportAsPeerKeys(t *testing.T) {
	sender := testManager(t)
	recipient := testManager(t)

	autoUUID, err := sender.CreateAutoKey()
	if err != nil {
		t.Fatalf("CreateAutoKey: %v", err)
	}
	dists, err := sender.CreateKeyDistributions()
	if err != nil {
		t.Fatalf("CreateKeyDistributions: %v", err)
	}
	if len(dists) != 1 {
		t.Fatalf("expected 1 distribution, got %d", len(dists))
	}
	if err := recipient.ProcessKeyDistributions(dists, "peer-a"); err != nil {
		t.Fatalf("ProcessKeyDistributions: %v", err)
	}
	got, err := recipient.ResolveKeyObjuuid("peer-a")
	if err != nil {
		t.Fatalf("ResolveKeyObjuuid: %v", err)
	}
	if got != autoUUID {
		t.Fatalf("expected %q, got %q", autoUUID, got)
	}
	recipientKey, err := recipient.DecryptKey(dists[0].Objuuid)
	if err != nil {
		t.Fatalf("DecryptKey: %v", err)
	}
	wantKey, err := dists[0].Key()
	if err != nil {
		t.Fatalf("dists[0].Key(): %v", err)
	}
	if recipientKey != wantKey {
		t.Fatalf("recipient key mismatch")
	}
}

// TestCreateKeyDistributionsEmptyEncodesAsEmptyList guards against a
// regression where an agent with no unexpired automatic keys would send
// peers {"distributions": null} instead of {"distributions": []}, which
// other stembot implementations (Rust serde, Python pydantic) reject as a
// type error during key exchange.
func TestCreateKeyDistributionsEmptyEncodesAsEmptyList(t *testing.T) {
	m := testManager(t)
	dists, err := m.CreateKeyDistributions()
	if err != nil {
		t.Fatalf("CreateKeyDistributions: %v", err)
	}
	if dists == nil {
		t.Fatalf("expected a non-nil empty slice, got nil")
	}
	raw, err := json.Marshal(models.ExchangeKeys{Distributions: dists, Src: "g1"})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"distributions":[]`) {
		t.Fatalf("expected distributions to encode as [], got %s", raw)
	}
}
