package dao

import (
	"encoding/json"
	"fmt"
)

// Object is a handle to a single persisted document in a collection. T must
// be JSON (un)marshalable; mutate Value freely and call Commit to persist.
type Object[T any] struct {
	Objuuid string
	Coluuid string
	Value   T
	doc     *Document
}

// NewObject loads an existing object, or creates one (with the zero value of
// T) if objuuid is not yet stored.
func NewObject[T any](coluuid, objuuid string, doc *Document) (*Object[T], error) {
	raw, err := doc.GetObjectValue(objuuid)
	if err != nil {
		var zero T
		defaultVal, marshalErr := json.Marshal(zero)
		if marshalErr != nil {
			return nil, marshalErr
		}
		if err := doc.CreateObjectWithValue(coluuid, objuuid, defaultVal); err != nil {
			return nil, err
		}
		raw, err = doc.GetObjectValue(objuuid)
		if err != nil {
			return nil, err
		}
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("dao: decoding object %s: %w", objuuid, err)
	}
	return &Object[T]{Objuuid: objuuid, Coluuid: coluuid, Value: value, doc: doc}, nil
}

// LoadObject loads an object that is expected to already exist, returning an
// error if it does not. Unlike NewObject, it never creates a placeholder;
// this is required when hydrating objuuids from a query result (see
// Collection.loadAll), since those objuuids may have been concurrently
// deleted (e.g. by another Pop) between the query and the load. Falling
// back to create-on-missing there would resurrect deleted objects with
// zero-value content and race with concurrent callers re-creating the same
// objuuid, tripping the TBL_OBJECTS.OBJUUID unique constraint.
func LoadObject[T any](coluuid, objuuid string, doc *Document) (*Object[T], error) {
	raw, err := doc.GetObjectValue(objuuid)
	if err != nil {
		return nil, err
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("dao: decoding object %s: %w", objuuid, err)
	}
	return &Object[T]{Objuuid: objuuid, Coluuid: coluuid, Value: value, doc: doc}, nil
}

// PopObject atomically deletes and loads an object that is expected to
// already exist, returning an error if it does not (including if a
// concurrent caller already popped it first). Use this instead of
// LoadObject followed by a separate delete whenever the load is meant to
// consume the object, since the separate steps would otherwise race with
// concurrent poppers of the same objuuid.
func PopObject[T any](coluuid, objuuid string, doc *Document) (*Object[T], error) {
	raw, err := doc.PopObjectValue(objuuid)
	if err != nil {
		return nil, err
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("dao: decoding object %s: %w", objuuid, err)
	}
	return &Object[T]{Objuuid: objuuid, Coluuid: coluuid, Value: value, doc: doc}, nil
}

// Commit persists the current state of o.Value.
func (o *Object[T]) Commit() error {
	raw, err := json.Marshal(o.Value)
	if err != nil {
		return err
	}
	return o.doc.CommitObject(o.Coluuid, o.Objuuid, raw)
}

// Destroy deletes this object from the database.
func (o *Object[T]) Destroy() error {
	return o.doc.DeleteObject(o.Objuuid)
}
