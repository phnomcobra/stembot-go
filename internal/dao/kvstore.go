package dao

import "encoding/json"

// KeyValuePair mirrors Rust/Python's KeyValuePair model stored in the
// kvstore collection.
type KeyValuePair struct {
	Name    string          `json:"name"`
	Value   json.RawMessage `json:"value"`
	Objuuid *string         `json:"objuuid"`
	Coluuid *string         `json:"coluuid"`
}

// KVStore is a persistent key-value store backed by Collection[KeyValuePair].
type KVStore struct {
	collection *Collection[KeyValuePair]
}

// NewKVStore opens the kvstore collection. connectionStr defaults to
// DbPath("kvstore") (kvstore.sqlite) when empty.
func NewKVStore(connectionStr string) (*KVStore, error) {
	if connectionStr == "" {
		connectionStr = DbPath("kvstore")
	}
	col, err := NewCollection[KeyValuePair]("kvstore", connectionStr)
	if err != nil {
		return nil, err
	}
	if err := col.CreateAttribute("name", "/name"); err != nil {
		return nil, err
	}
	return &KVStore{collection: col}, nil
}

// Get returns the stored value for name, seeding it with defaultVal
// (defaulting to JSON null) if absent.
func (s *KVStore) Get(name string, defaultVal json.RawMessage) (json.RawMessage, error) {
	results, err := s.collection.Find([]Query{{"name", name}})
	if err != nil {
		return nil, err
	}
	if len(results) > 0 {
		return results[0].Value.Value, nil
	}
	if defaultVal == nil {
		defaultVal = json.RawMessage("null")
	}
	if _, err := s.collection.BuildObject(KeyValuePair{Name: name, Value: defaultVal}); err != nil {
		return nil, err
	}
	return defaultVal, nil
}

// Commit stores value under name, creating or updating the record.
func (s *KVStore) Commit(name string, value json.RawMessage) error {
	results, err := s.collection.Find([]Query{{"name", name}})
	if err != nil {
		return err
	}
	if len(results) > 0 {
		results[0].Value.Value = value
		return results[0].Commit()
	}
	_, err = s.collection.BuildObject(KeyValuePair{Name: name, Value: value})
	return err
}

// Delete removes the record stored under name.
func (s *KVStore) Delete(name string) error {
	_, err := s.collection.Pop([]Query{{"name", name}})
	return err
}

// Vacuum reclaims space from the underlying document store.
func (s *KVStore) Vacuum() error { return s.collection.Vacuum() }

// GetAll returns every stored name/value pair.
func (s *KVStore) GetAll() (map[string]json.RawMessage, error) {
	all, err := s.collection.Find(nil)
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(all))
	for _, kv := range all {
		out[kv.Value.Name] = kv.Value.Value
	}
	return out, nil
}
