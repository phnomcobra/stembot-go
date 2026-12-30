// Package cryptoutil (keymanager.go) implements local key lifecycle and
// encrypted key storage, mirroring stembot-rust's crypto.rs.
//
// Simplification vs. stembot-rust: the master key is always stored in an
// owner-only-readable file (stembot-master.key) next to the kvstore
// database. stembot-rust additionally tries the OS keyring before falling
// back to this file; since stembot-go targets containerized/headless
// deployments (see docker-compose.yml) where an OS keyring is rarely
// available anyway, only the file-backed path is implemented here.
package cryptoutil

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/phnomcobra/stembot-go/internal/collections"
	"github.com/phnomcobra/stembot-go/internal/dao"
	"github.com/phnomcobra/stembot-go/internal/models"
)

const (
	userKeyLifetimeSecs = 600.0
	autoKeyLifetimeSecs = 90.0 * 24.0 * 60.0 * 60.0
	keyDeprecationSecs  = 30.0 * 24.0 * 60.0 * 60.0
	masterKeyFileName   = "stembot-master.key"
)

func unixNow() float64 { return float64(time.Now().UnixNano()) / 1e9 }

var (
	globalKeyManager     *KeyManager
	globalKeyManagerOnce sync.Once
	globalKeyManagerErr  error
)

// GlobalKeyManager returns the process-wide KeyManager singleton,
// initializing it on first use.
func GlobalKeyManager() (*KeyManager, error) {
	globalKeyManagerOnce.Do(func() {
		globalKeyManager, globalKeyManagerErr = NewKeyManager()
	})
	return globalKeyManager, globalKeyManagerErr
}

// KeyManager manages encrypted user, automatic, and distributed keys in the
// shared key collection.
type KeyManager struct {
	masterKey [32]byte
	keys      *dao.Collection[models.Key]
}

// NewKeyManager loads the master key, opens the shared key collection, and
// seeds an automatic key if the collection is empty.
func NewKeyManager() (*KeyManager, error) {
	masterKey, err := loadOrCreateFileMasterKey(masterKeyPath())
	if err != nil {
		return nil, fmt.Errorf("cryptoutil: load master key: %w", err)
	}
	keys, err := collections.OpenKeys()
	if err != nil {
		return nil, err
	}
	m := &KeyManager{masterKey: masterKey, keys: keys}
	ids, err := m.keys.ListObjuuids()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		if _, err := m.CreateAutoKey(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func masterKeyPath() string {
	return filepath.Join(filepath.Dir(dao.DbPath("kvstore")), masterKeyFileName)
}

// newKeyManagerWithCollection builds a KeyManager over an explicit keys
// collection and master key, bypassing the process-wide singletons. Used by
// tests to exercise the key lifecycle against an isolated in-memory store.
func newKeyManagerWithCollection(masterKey [32]byte, keys *dao.Collection[models.Key]) *KeyManager {
	return &KeyManager{masterKey: masterKey, keys: keys}
}

func loadOrCreateFileMasterKey(path string) ([32]byte, error) {
	var key [32]byte
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) != 32 {
			return key, fmt.Errorf("master key contains %d bytes, expected 32", len(data))
		}
		copy(key[:], data)
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return key, err
	}

	if _, err := randRead(key[:]); err != nil {
		return key, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return loadOrCreateFileMasterKey(path)
		}
		return key, err
	}
	defer f.Close()
	if _, err := f.Write(key[:]); err != nil {
		return key, err
	}
	return key, f.Sync()
}

// CreateUserKey derives and stores a passphrase-based user key for objuuid,
// valid for ten minutes. agtuuid, when non-empty, limits the key to that peer.
func (m *KeyManager) CreateUserKey(objuuid, passphrase, agtuuid string) error {
	rawKey := DeriveUserKey(passphrase, objuuid)
	var agt *string
	if agtuuid != "" {
		agt = &agtuuid
	}
	return m.storeKey(objuuid, rawKey, models.KeyTypeUser, agt, userKeyLifetimeSecs)
}

// CreateAutoKey generates and stores a random automatic key (valid for 90
// days), returning its object UUID.
func (m *KeyManager) CreateAutoKey() (string, error) {
	var rawKey [32]byte
	if _, err := randRead(rawKey[:]); err != nil {
		return "", err
	}
	obj, err := m.keys.GetObject("")
	if err != nil {
		return "", err
	}
	id := obj.Objuuid
	if err := m.storeKey(id, rawKey, models.KeyTypeAuto, nil, autoKeyLifetimeSecs); err != nil {
		return "", err
	}
	return id, nil
}

// CreateDistKey stores a received key as a distributed key for agtuuid. ttl
// must be finite and greater than zero.
func (m *KeyManager) CreateDistKey(objuuid string, rawKey [32]byte, agtuuid string, ttl float64) error {
	if math.IsNaN(ttl) || math.IsInf(ttl, 0) || ttl <= 0 {
		return errors.New("distributed key TTL must be positive")
	}
	return m.storeKey(objuuid, rawKey, models.KeyTypeDist, &agtuuid, ttl)
}

func (m *KeyManager) storeKey(objuuid string, rawKey [32]byte, keyType models.KeyType, agtuuid *string, ttl float64) error {
	obj, err := m.keys.GetObject(objuuid)
	if err != nil {
		return err
	}
	createTime := unixNow()
	obj.Value.CreateTime = createTime
	obj.Value.ExpireTime = createTime + ttl
	obj.Value.Type = keyType
	obj.Value.Agtuuid = agtuuid
	id := objuuid
	obj.Value.Objuuid = &id
	coluuid := obj.Coluuid
	obj.Value.Coluuid = &coluuid

	wrappingKey := wrappingKeyFor(&obj.Value, m.masterKey)
	nonce, tag, ciphertext, err := Encrypt(wrappingKey, rawKey[:])
	if err != nil {
		return err
	}
	enc := base64.StdEncoding.EncodeToString(ciphertext)
	nonceB64 := base64.StdEncoding.EncodeToString(nonce[:])
	tagB64 := base64.StdEncoding.EncodeToString(tag)
	obj.Value.EncryptedKey = &enc
	obj.Value.Nonce = &nonceB64
	obj.Value.Tag = &tagB64
	return obj.Commit()
}

// DecryptKey decrypts and returns a stored key. Unknown and expired records
// are destroyed; records whose authentication check fails are also
// destroyed before an error is returned.
func (m *KeyManager) DecryptKey(objuuid string) ([32]byte, error) {
	var zero [32]byte
	obj, err := m.keys.GetObject(objuuid)
	if err != nil {
		return zero, err
	}
	if obj.Value.Type == models.KeyTypeUnknown {
		_ = obj.Destroy()
		return zero, fmt.Errorf("unknown key requested: %s", objuuid)
	}
	if unixNow() >= obj.Value.ExpireTime {
		_ = obj.Destroy()
		return zero, fmt.Errorf("key '%s' has expired", objuuid)
	}

	decode := func(v *string, name string) ([]byte, error) {
		if v == nil {
			return nil, fmt.Errorf("key '%s' is missing %s", objuuid, name)
		}
		return base64.StdEncoding.DecodeString(*v)
	}
	encryptedKey, err := decode(obj.Value.EncryptedKey, "encrypted_key")
	if err != nil {
		return zero, err
	}
	nonce, err := decode(obj.Value.Nonce, "nonce")
	if err != nil {
		return zero, err
	}
	tag, err := decode(obj.Value.Tag, "tag")
	if err != nil {
		return zero, err
	}
	wrappingKey := wrappingKeyFor(&obj.Value, m.masterKey)
	raw, err := Decrypt(wrappingKey, nonce, tag, encryptedKey)
	if err != nil {
		_ = obj.Destroy()
		return zero, fmt.Errorf("key integrity check failed for '%s': %w", objuuid, err)
	}
	if len(raw) != 32 {
		return zero, fmt.Errorf("key '%s' has %d bytes, expected 32", objuuid, len(raw))
	}
	var out [32]byte
	copy(out[:], raw)
	return out, nil
}

func keyPriority(t models.KeyType) int {
	switch t {
	case models.KeyTypeDist:
		return 0
	case models.KeyTypeUser:
		return 1
	case models.KeyTypeAuto:
		return 2
	default:
		return 3
	}
}

// ResolveKeyObjuuid selects the best key UUID for an optional peer UUID.
// Keys assigned to the peer and unassigned keys are candidates. Distributed
// keys take precedence over user keys, which take precedence over automatic
// keys; ties prefer the later expiration time. Returns "" if no candidate exists.
func (m *KeyManager) ResolveKeyObjuuid(agtuuid string) (string, error) {
	all, err := m.keys.Find(nil)
	if err != nil {
		return "", err
	}
	candidates := all[:0:0]
	for _, k := range all {
		if k.Value.Agtuuid == nil || (agtuuid != "" && *k.Value.Agtuuid == agtuuid) {
			candidates = append(candidates, k)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		pi, pj := keyPriority(candidates[i].Value.Type), keyPriority(candidates[j].Value.Type)
		if pi != pj {
			return pi < pj
		}
		return candidates[i].Value.ExpireTime > candidates[j].Value.ExpireTime
	})
	if len(candidates) == 0 || candidates[0].Value.Objuuid == nil {
		return "", nil
	}
	return *candidates[0].Value.Objuuid, nil
}

// CreateKeyDistributions builds distributions for all unexpired automatic
// keys. Keys that cannot be decrypted are skipped.
func (m *KeyManager) CreateKeyDistributions() ([]models.KeyDistribution, error) {
	all, err := m.keys.Find(nil)
	if err != nil {
		return nil, err
	}
	var out []models.KeyDistribution
	now := unixNow()
	for _, k := range all {
		if k.Value.Type != models.KeyTypeAuto || k.Value.ExpireTime <= now {
			continue
		}
		if k.Value.Objuuid == nil {
			continue
		}
		objuuid := *k.Value.Objuuid
		raw, err := m.DecryptKey(objuuid)
		if err != nil {
			continue
		}
		out = append(out, models.KeyDistribution{
			B64Key:  base64.StdEncoding.EncodeToString(raw[:]),
			Objuuid: objuuid,
			Ttl:     k.Value.Ttl(),
		})
	}
	return out, nil
}

// ProcessKeyDistributions stores received distributions as keys associated
// with agtuuid.
func (m *KeyManager) ProcessKeyDistributions(distributions []models.KeyDistribution, agtuuid string) error {
	for _, d := range distributions {
		raw, err := base64.StdEncoding.DecodeString(d.B64Key)
		if err != nil {
			return err
		}
		if len(raw) != 32 {
			return fmt.Errorf("expected a 32-byte key, got %d bytes", len(raw))
		}
		var key [32]byte
		copy(key[:], raw)
		if err := m.CreateDistKey(d.Objuuid, key, agtuuid, d.Ttl); err != nil {
			return err
		}
	}
	return nil
}

// DeleteDistKey deletes the key identified by objuuid if it is a distributed
// key. No-op if the UUID is absent or identifies another key type.
func (m *KeyManager) DeleteDistKey(objuuid string) error {
	ids, err := m.keys.ListObjuuids()
	if err != nil {
		return err
	}
	found := false
	for _, id := range ids {
		if id == objuuid {
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	obj, err := m.keys.GetObject(objuuid)
	if err != nil {
		return err
	}
	if obj.Value.Type == models.KeyTypeDist {
		return obj.Destroy()
	}
	return nil
}

// DeleteExpiredKeys deletes all key records whose expiration time has
// passed, or whose type is Unknown regardless of expiration.
func (m *KeyManager) DeleteExpiredKeys() error {
	all, err := m.keys.Find(nil)
	if err != nil {
		return err
	}
	now := unixNow()
	for _, k := range all {
		if now >= k.Value.ExpireTime || k.Value.Type == models.KeyTypeUnknown {
			_ = k.Destroy()
		}
	}
	return nil
}

// AllAutoKeysDeprecated returns whether every automatic key is at least 30
// days old (true if there are no automatic keys at all).
func (m *KeyManager) AllAutoKeysDeprecated() (bool, error) {
	all, err := m.keys.Find(nil)
	if err != nil {
		return false, err
	}
	cutoff := unixNow() - keyDeprecationSecs
	for _, k := range all {
		if k.Value.Type == models.KeyTypeAuto && k.Value.CreateTime >= cutoff {
			return false, nil
		}
	}
	return true, nil
}

// Describe returns metadata for every key record that has an object UUID.
func (m *KeyManager) Describe() ([]models.KeyMetadata, error) {
	all, err := m.keys.Find(nil)
	if err != nil {
		return nil, err
	}
	out := make([]models.KeyMetadata, 0, len(all))
	for _, k := range all {
		if k.Value.Objuuid == nil {
			continue
		}
		out = append(out, models.KeyMetadata{
			Objuuid: *k.Value.Objuuid,
			Type:    k.Value.Type,
			Agtuuid: k.Value.Agtuuid,
			Ttl:     k.Value.Ttl(),
		})
	}
	return out, nil
}

// ResolveForURL resolves and decrypts the preferred key for a peer URL.
// Loopback URLs use localAgtuuid; other URLs are matched to a configured
// peer by hostname and effective port.
func (m *KeyManager) ResolveForURL(rawURL, localAgtuuid string) (string, [32]byte, error) {
	var zero [32]byte
	target, err := url.Parse(rawURL)
	if err != nil {
		return "", zero, err
	}
	hostname := target.Hostname()

	var agtuuid string
	switch hostname {
	case "localhost", "127.0.0.1", "::1", "0.0.0.0":
		agtuuid = localAgtuuid
	default:
		peersCol, err := collections.OpenPeers()
		if err != nil {
			return "", zero, err
		}
		peerObjs, err := peersCol.Find(nil)
		if err != nil {
			return "", zero, err
		}
		for _, p := range peerObjs {
			if p.Value.URL == nil {
				continue
			}
			parsed, err := url.Parse(*p.Value.URL)
			if err != nil {
				continue
			}
			if parsed.Hostname() == target.Hostname() && effectivePort(parsed) == effectivePort(target) {
				if p.Value.Agtuuid != nil {
					agtuuid = *p.Value.Agtuuid
				}
				break
			}
		}
	}

	keyuuid, err := m.ResolveKeyObjuuid(agtuuid)
	if err != nil {
		return "", zero, err
	}
	if keyuuid == "" {
		return "", zero, fmt.Errorf("unable to resolve a key UUID for peer URL '%s'", rawURL)
	}
	key, err := m.DecryptKey(keyuuid)
	if err != nil {
		return "", zero, err
	}
	return keyuuid, key, nil
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// wrappingKeyFor derives the 32-byte wrapping key for a Key record.
//
// Local-storage-only derivation: unlike the wire protocol, this does not
// need to be byte-compatible with stembot-rust/stembot-python (key storage
// is implementation-local; see CHANGELOG 3.0.0 migration notes). It only
// needs to be internally consistent.
func wrappingKeyFor(k *models.Key, masterKey [32]byte) [32]byte {
	h := sha256.New()
	write := func(s *string) {
		if s == nil {
			h.Write([]byte("None"))
		} else {
			h.Write([]byte(*s))
		}
	}
	write(k.Coluuid)
	write(k.Objuuid)
	write(k.Agtuuid)
	h.Write([]byte(k.Type.Display()))
	var buf [8]byte
	putFloat64(buf[:], k.CreateTime)
	h.Write(buf[:])
	putFloat64(buf[:], k.ExpireTime)
	h.Write(buf[:])
	h.Write(masterKey[:])
	sum := h.Sum(nil)
	var out [32]byte
	copy(out[:], sum)
	return out
}

func putFloat64(buf []byte, f float64) {
	bits := math.Float64bits(f)
	for i := 0; i < 8; i++ {
		buf[i] = byte(bits >> (8 * i))
	}
}
