package models

import "fmt"
import "encoding/base64"

// KeyType is the category of a locally stored key.
//
// The lowercase JSON wire value is part of the wire and database formats,
// matching Python's StrEnum value (e.g. KeyType.USER.value == "user").
type KeyType string

const (
	KeyTypeUser    KeyType = "user"
	KeyTypeAuto    KeyType = "auto"
	KeyTypeDist    KeyType = "dist"
	KeyTypeUnknown KeyType = "unknown"
)

// Display renders the uppercase form used only by Key.WrappingKey's hash input.
func (k KeyType) Display() string {
	switch k {
	case KeyTypeUser:
		return "USER"
	case KeyTypeAuto:
		return "AUTO"
	case KeyTypeDist:
		return "DIST"
	default:
		return "UNKNOWN"
	}
}

// Key is an encrypted key record stored in the local "keys" collection.
type Key struct {
	EncryptedKey *string `json:"encrypted_key"`
	Nonce        *string `json:"nonce"`
	Tag          *string `json:"tag"`
	CreateTime   float64 `json:"create_time"`
	ExpireTime   float64 `json:"expire_time"`
	Type         KeyType `json:"type"`
	Agtuuid      *string `json:"agtuuid"`
	Objuuid      *string `json:"objuuid"`
	Coluuid      *string `json:"coluuid"`
}

func strOr(s *string, fallback string) string {
	if s == nil {
		return fallback
	}
	return *s
}

// Ttl returns the remaining lifetime in seconds; negative means expired.
func (k *Key) Ttl() float64 {
	return k.ExpireTime - unixNow()
}

func orNone(s *string) string {
	return strOr(s, "None")
}

func (k *Key) wrappingKeySeed() string {
	return fmt.Sprintf("%s%s%s%s", orNone(k.Coluuid), orNone(k.Objuuid), orNone(k.Agtuuid), k.Type.Display())
}

// KeyDistribution is a key and its UUID and lifetime, encoded for
// distribution to a peer.
type KeyDistribution struct {
	B64Key  string  `json:"b64_key"`
	Objuuid string  `json:"objuuid"`
	Ttl     float64 `json:"ttl"`
}

// NewKeyDistribution creates a distribution from raw key bytes, a UUID, and a lifetime.
func NewKeyDistribution(key [32]byte, objuuid string, ttl float64) KeyDistribution {
	return KeyDistribution{B64Key: base64.StdEncoding.EncodeToString(key[:]), Objuuid: objuuid, Ttl: ttl}
}

// Key decodes B64Key, requiring it to contain exactly 32 bytes.
func (d KeyDistribution) Key() ([32]byte, error) {
	var out [32]byte
	raw, err := base64.StdEncoding.DecodeString(d.B64Key)
	if err != nil {
		return out, err
	}
	if len(raw) != 32 {
		return out, fmt.Errorf("expected a 32-byte key, got %d bytes", len(raw))
	}
	copy(out[:], raw)
	return out, nil
}

// KeyMetadata is public, non-secret information describing a stored key.
type KeyMetadata struct {
	Objuuid string  `json:"objuuid"`
	Type    KeyType `json:"type"`
	Agtuuid *string `json:"agtuuid"`
	Ttl     float64 `json:"ttl"`
}
