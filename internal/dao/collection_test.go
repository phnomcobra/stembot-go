package dao

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

// Fruit mirrors the Rust/Python test fixture used to exercise the query engine.
type Fruit struct {
	Name    string  `json:"name"`
	Size    int64   `json:"size"`
	Color   string  `json:"color"`
	Objuuid *string `json:"objuuid"`
	Coluuid *string `json:"coluuid"`
}

func makeFruitCollection(t *testing.T) *Collection[Fruit] {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", uuid.NewString())
	name := fmt.Sprintf("fruits-%s", uuid.NewString())
	col, err := NewCollection[Fruit](name, dsn)
	if err != nil {
		t.Fatalf("NewCollection: %v", err)
	}
	for _, attr := range []string{"color", "size", "name"} {
		if err := col.CreateAttribute(attr, "/"+attr); err != nil {
			t.Fatalf("CreateAttribute(%s): %v", attr, err)
		}
	}

	items := []Fruit{
		{Name: "apple", Size: 4, Color: "red"},
		{Name: "lime", Size: 2, Color: "green"},
		{Name: "lemon", Size: 2, Color: "yellow"},
		{Name: "grape", Size: 1, Color: "green"},
	}
	for _, item := range items {
		obj, err := col.GetObject("")
		if err != nil {
			t.Fatalf("GetObject: %v", err)
		}
		obj.Value = item
		if err := obj.Commit(); err != nil {
			t.Fatalf("Commit: %v", err)
		}
	}
	return col
}

func findLen(t *testing.T, col *Collection[Fruit], queries []Query) int {
	t.Helper()
	got, err := col.Find(queries)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	return len(got)
}

func TestFindAll(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, nil); n != 4 {
		t.Fatalf("expected 4, got %d", n)
	}
}

func TestFindOpStartswith(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"name", "$startswith:lem"}}); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}

func TestFindOpEndswith(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"name", "$endswith:mon"}}); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}

func TestFindOpContains(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"name", "$contains:emo"}}); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}

func TestFindOpInside(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"color", "$inside:red and yellow"}}); n != 2 {
		t.Fatalf("expected 2, got %d", n)
	}
}

func TestFindOpRegex(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"color", "$regex:^gr.*n$"}}); n != 2 {
		t.Fatalf("expected 2, got %d", n)
	}
}

func TestFindOpGt(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"size", "$gt:2"}}); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}

func TestFindOpGte(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"size", "$gte:2"}}); n != 3 {
		t.Fatalf("expected 3, got %d", n)
	}
}

func TestFindOpLt(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"size", "$lt:4"}}); n != 3 {
		t.Fatalf("expected 3, got %d", n)
	}
}

func TestFindOpLte(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"size", "$lte:4"}}); n != 4 {
		t.Fatalf("expected 4, got %d", n)
	}
}

func TestFindOpEq(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"color", "$eq:red"}}); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
	if n := findLen(t, col, []Query{{"color", "red"}}); n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}

func TestFindOpNotEq(t *testing.T) {
	col := makeFruitCollection(t)
	if n := findLen(t, col, []Query{{"color", "$!eq:red"}}); n != 3 {
		t.Fatalf("expected 3, got %d", n)
	}
}

func TestPopDeletesMatches(t *testing.T) {
	col := makeFruitCollection(t)
	popped, err := col.Pop([]Query{{"color", "red"}})
	if err != nil {
		t.Fatalf("Pop: %v", err)
	}
	if len(popped) != 1 {
		t.Fatalf("expected 1 popped, got %d", len(popped))
	}
	if n := findLen(t, col, nil); n != 3 {
		t.Fatalf("expected 3 remaining, got %d", n)
	}
}

// TestPopDoesNotResurrectAlreadyRemovedObjects guards against a regression
// where popping an objuuid whose row was already deleted (e.g. by a
// concurrent Pop racing on overlapping query results) would silently
// fabricate a new zero-value placeholder object instead of skipping it, and
// could trip the TBL_OBJECTS.OBJUUID unique constraint under real
// concurrency.
func TestPopDoesNotResurrectAlreadyRemovedObjects(t *testing.T) {
	col := makeFruitCollection(t)
	ids, err := col.FindObjuuids([]Query{{"color", "red"}})
	if err != nil {
		t.Fatalf("FindObjuuids: %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("expected 1 match, got %d", len(ids))
	}

	first, err := col.loadAll(ids, true)
	if err != nil {
		t.Fatalf("loadAll (first): %v", err)
	}
	if len(first) != 1 {
		t.Fatalf("expected 1 object on first pop, got %d", len(first))
	}

	// Simulate a second, racing caller that queried the same (now stale)
	// objuuid before the first caller's delete landed.
	second, err := col.loadAll(ids, true)
	if err != nil {
		t.Fatalf("loadAll (second): %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("expected 0 objects for an already-removed objuuid, got %d", len(second))
	}
	if n := findLen(t, col, nil); n != 3 {
		t.Fatalf("expected 3 remaining, got %d", n)
	}
}

// TestPopObjectIsAtomicUnderConcurrency guards against a subtler version of
// the same race: with a separate read-then-delete, two concurrent poppers
// of the same objuuid could each successfully read the object before either
// deleted it, both believing they now own it (e.g. duplicate message
// delivery), not just both losing to a warning. PopObject's single
// DELETE ... RETURNING statement guarantees only one concurrent caller for
// a given objuuid can ever get the value back.
func TestPopObjectIsAtomicUnderConcurrency(t *testing.T) {
	col := makeFruitCollection(t)
	obj, err := col.GetObject("")
	if err != nil {
		t.Fatalf("GetObject: %v", err)
	}
	obj.Value = Fruit{Name: "kiwi", Color: "brown"}
	if err := obj.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	objuuid := obj.Objuuid

	const attempts = 50
	var wg sync.WaitGroup
	var successes int32
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := PopObject[Fruit](col.Coluuid, objuuid, col.doc); err == nil {
				atomic.AddInt32(&successes, 1)
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("expected exactly 1 successful concurrent pop of %d attempts, got %d", attempts, successes)
	}
}

func TestLoadObjectDoesNotCreateMissingObject(t *testing.T) {
	col := makeFruitCollection(t)
	missing := uuid.NewString()
	if _, err := LoadObject[Fruit](col.Coluuid, missing, col.doc); err == nil {
		t.Fatalf("expected an error loading a missing object")
	}
	ids, err := col.ListObjuuids()
	if err != nil {
		t.Fatalf("ListObjuuids: %v", err)
	}
	for _, id := range ids {
		if id == missing {
			t.Fatalf("LoadObject must not create a placeholder for a missing objuuid")
		}
	}
}

func TestReadKeyAtPath(t *testing.T) {
	var doc any
	jsonVal := map[string]any{
		"a": []any{map[string]any{"b": "found"}},
	}
	doc = jsonVal
	v, ok := ReadKeyAtPath("/a/0/b", doc)
	if !ok || v != "found" {
		t.Fatalf("expected found, got %v ok=%v", v, ok)
	}
	if _, ok := ReadKeyAtPath("/a/9/b", doc); ok {
		t.Fatalf("expected out of range index to fail")
	}
}
