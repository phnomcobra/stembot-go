package dao

import (
	"fmt"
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
