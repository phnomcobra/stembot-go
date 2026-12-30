// Package models defines the wire-format data structures shared by
// stembot-go, stembot-rust, and stembot-python. JSON field names, enum
// string values, and default-on-missing-field behavior must stay in sync
// across all three implementations.
package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

func unixNow() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

func unixNowPtr() *float64 {
	t := unixNow()
	return &t
}

func genUUID() string {
	return uuid.NewString()
}

// rawHasKey reports whether data (a JSON object) contains key, so callers can
// distinguish an absent field (apply a default) from an explicit JSON null.
func rawHasKey(data []byte, key string) bool {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	_, ok := raw[key]
	return ok
}

// mergeType marshals v, then injects a top-level "type": kind field,
// mirroring Rust's #[serde(tag = "type")] internally-tagged enum encoding.
func mergeType(v any, kind string) ([]byte, error) {
	inner, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(inner, &m); err != nil {
		return nil, err
	}
	kindJSON, err := json.Marshal(kind)
	if err != nil {
		return nil, err
	}
	m["type"] = kindJSON
	return json.Marshal(m)
}

func peekType(data []byte) (string, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return "", err
	}
	return head.Type, nil
}
