package dao

import (
	"encoding/json"
	"fmt"
	"log/slog"
)

// Collection is a named, typed, SQLite-backed collection of documents.
//
// Cloning a Collection is cheap in the Rust implementation because Document
// wraps a shared connection; in Go, Collection simply holds a pointer to the
// shared *Document, so copies naturally share state too.
type Collection[T any] struct {
	Name          string
	Coluuid       string
	ConnectionStr string
	doc           *Document
}

// NewCollection opens or creates a named collection. connectionStr defaults
// to "{name}.sqlite" if empty.
func NewCollection[T any](name string, connectionStr string) (*Collection[T], error) {
	connStr := connectionStr
	if connStr == "" {
		connStr = fmt.Sprintf("%s.sqlite", name)
	}
	doc, err := NewDocument(connStr)
	if err != nil {
		return nil, err
	}
	collections, err := doc.ListCollections()
	if err != nil {
		return nil, err
	}
	coluuid, ok := collections[name]
	if !ok {
		coluuid, err = doc.CreateCollection(name)
		if err != nil {
			return nil, err
		}
	}
	return &Collection[T]{Name: name, Coluuid: coluuid, ConnectionStr: connStr, doc: doc}, nil
}

// Destroy deletes the entire collection (and all its objects).
func (c *Collection[T]) Destroy() error {
	return c.doc.DeleteCollection(c.Coluuid)
}

// CreateAttribute creates or updates an indexed attribute. If the attribute
// already exists with a different path, it is deleted and rebuilt.
func (c *Collection[T]) CreateAttribute(attribute, path string) error {
	attributes, err := c.doc.ListAttributes(c.Coluuid)
	if err != nil {
		return err
	}
	for _, a := range attributes {
		if a.Attribute == attribute {
			if a.Expression == path {
				return nil
			}
			if err := c.doc.DeleteAttribute(c.Coluuid, attribute); err != nil {
				return err
			}
			break
		}
	}
	return c.doc.CreateAttribute(c.Coluuid, attribute, path)
}

func (c *Collection[T]) DeleteAttribute(attribute string) error {
	return c.doc.DeleteAttribute(c.Coluuid, attribute)
}

// GetObject returns an existing or new Object[T]. A random UUID is generated
// when objuuid is "".
func (c *Collection[T]) GetObject(objuuid string) (*Object[T], error) {
	if objuuid == "" {
		objuuid = GetUUID()
	}
	return NewObject[T](c.Coluuid, objuuid, c.doc)
}

// UpsertObject commits obj as a new or updated object. If obj's serialized
// form has a non-empty "objuuid" field, that UUID is used as the key;
// otherwise a fresh UUID is generated.
func (c *Collection[T]) UpsertObject(obj T) (*Object[T], error) {
	raw, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	var withID struct {
		Objuuid *string `json:"objuuid"`
	}
	objuuid := ""
	if err := json.Unmarshal(raw, &withID); err == nil && withID.Objuuid != nil && *withID.Objuuid != "" {
		objuuid = *withID.Objuuid
	} else {
		objuuid = GetUUID()
	}
	if err := c.doc.CommitObject(c.Coluuid, objuuid, raw); err != nil {
		return nil, err
	}
	return c.GetObject(objuuid)
}

// BuildObject is an alias for UpsertObject.
func (c *Collection[T]) BuildObject(obj T) (*Object[T], error) {
	return c.UpsertObject(obj)
}

// ── Search ─────────────────────────────────────────────────────────────────

// Find returns all objects matching every query (intersection). An empty
// queries slice returns all objects.
func (c *Collection[T]) Find(queries []Query) ([]*Object[T], error) {
	objuuids, err := c.doc.FindObjuuids(c.Coluuid, queries)
	if err != nil {
		return nil, err
	}
	return c.loadAll(objuuids, false)
}

// Pop is like Find, but deletes each matched object before returning it.
func (c *Collection[T]) Pop(queries []Query) ([]*Object[T], error) {
	objuuids, err := c.doc.FindObjuuids(c.Coluuid, queries)
	if err != nil {
		return nil, err
	}
	return c.loadAll(objuuids, true)
}

// FindLimited is like Find, but returns at most limit objects.
func (c *Collection[T]) FindLimited(queries []Query, limit int) ([]*Object[T], error) {
	objuuids, err := c.doc.FindObjuuidsLimited(c.Coluuid, queries, &limit)
	if err != nil {
		return nil, err
	}
	return c.loadAll(objuuids, false)
}

// PopLimited is like Pop, but deletes and returns at most limit objects.
func (c *Collection[T]) PopLimited(queries []Query, limit int) ([]*Object[T], error) {
	objuuids, err := c.doc.FindObjuuidsLimited(c.Coluuid, queries, &limit)
	if err != nil {
		return nil, err
	}
	return c.loadAll(objuuids, true)
}

func (c *Collection[T]) loadAll(objuuids []string, remove bool) ([]*Object[T], error) {
	objects := make([]*Object[T], 0, len(objuuids))
	for _, objuuid := range objuuids {
		var (
			obj *Object[T]
			err error
		)
		if remove {
			obj, err = PopObject[T](c.Coluuid, objuuid, c.doc)
		} else {
			obj, err = LoadObject[T](c.Coluuid, objuuid, c.doc)
		}
		if err != nil {
			slog.Warn("discarding invalid object", "objuuid", objuuid, "error", err)
		} else {
			objects = append(objects, obj)
		}
	}
	return objects, nil
}

// FindObjuuids returns the object UUIDs matching the given queries.
func (c *Collection[T]) FindObjuuids(queries []Query) ([]string, error) {
	return c.doc.FindObjuuids(c.Coluuid, queries)
}

// ListObjuuids returns all object UUIDs in the collection.
func (c *Collection[T]) ListObjuuids() ([]string, error) {
	return c.doc.ListCollectionObjects(c.Coluuid)
}

// ListIndexEntries returns all index entries for attribute, as (objuuid, value) pairs.
func (c *Collection[T]) ListIndexEntries(attribute string) ([]Query, error) {
	return c.doc.ListIndexEntries(c.Coluuid, attribute)
}

// Vacuum reclaims space from the underlying document store.
func (c *Collection[T]) Vacuum() error { return c.doc.Vacuum() }

// ── Raw value access (used by the datastore package) ────────────────────────

func (c *Collection[T]) CommitRaw(objuuid string, value json.RawMessage) error {
	return c.doc.CommitObject(c.Coluuid, objuuid, value)
}

func (c *Collection[T]) GetRaw(objuuid string) (json.RawMessage, error) {
	return c.doc.GetObjectValue(objuuid)
}

func (c *Collection[T]) DeleteRaw(objuuid string) error {
	return c.doc.DeleteObject(objuuid)
}
