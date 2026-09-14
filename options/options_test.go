package options

import (
	"encoding/json"
	"testing"
)

func TestUpdateBodyMarshalWithInc(t *testing.T) {
	body := Update().Set("name", "Updated").SetInc("views", 2).SetInc("score", -5)

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if decoded["name"] != "Updated" {
		t.Errorf("expected name=Updated, got %#v", decoded["name"])
	}
	inc, ok := decoded["$inc"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected $inc object, got %#v", decoded["$inc"])
	}
	if inc["views"] != float64(2) {
		t.Errorf("expected views=2, got %#v", inc["views"])
	}
	if inc["score"] != float64(-5) {
		t.Errorf("expected score=-5, got %#v", inc["score"])
	}
}

func TestUpdateBodyMarshalWithoutInc(t *testing.T) {
	body := Update().Set("name", "Only Name")

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if decoded["name"] != "Only Name" {
		t.Errorf("expected name=Only Name, got %#v", decoded["name"])
	}
	if _, present := decoded["$inc"]; present {
		t.Errorf("did not expect $inc, got %#v", decoded["$inc"])
	}
}

func TestFieldFilterSerialization(t *testing.T) {
	empty, err := json.Marshal(&FieldFilter{})
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if string(empty) != "{}" {
		t.Errorf("expected empty object, got %s", empty)
	}

	filtered, err := json.Marshal(&FieldFilter{
		Ne:          "Ega",
		Contains:    "x",
		NotContains: "y",
		Gt:          10,
		Lt:          50,
	})
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(filtered, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if decoded["$ne"] != "Ega" {
		t.Errorf("expected $ne=Ega, got %#v", decoded["$ne"])
	}
	if decoded["$contains"] != "x" || decoded["$notContains"] != "y" {
		t.Errorf("unexpected contains filters: %#v", decoded)
	}
	if decoded["$gt"] != float64(10) || decoded["$lt"] != float64(50) {
		t.Errorf("unexpected range filters: %#v", decoded)
	}
}

func TestBulkBehaviorHeaderValue(t *testing.T) {
	cases := []struct {
		behavior BulkBehavior
		want     string
	}{
		{BulkNone, ""},
		{BulkCount, "count"},
		{BulkTotal, "total"},
	}

	for _, tc := range cases {
		if got := tc.behavior.HeaderValue(); got != tc.want {
			t.Errorf("HeaderValue(%d) = %q, want %q", tc.behavior, got, tc.want)
		}
	}
}

func TestSortDirectionValues(t *testing.T) {
	if SortAsc != 1 {
		t.Errorf("expected SortAsc 1, got %d", SortAsc)
	}
	if SortDesc != -1 {
		t.Errorf("expected SortDesc -1, got %d", SortDesc)
	}
}

func TestFindOptionsChain(t *testing.T) {
	opts := Find().SetLimit(10).SetSkip(2).SetSort("name").SetLookup("*").SetSelect([]interface{}{"name"}).SetOr([]interface{}{"a"})

	if opts.Limit == nil || *opts.Limit != 10 {
		t.Errorf("expected limit 10, got %#v", opts.Limit)
	}
	if opts.Skip == nil || *opts.Skip != 2 {
		t.Errorf("expected skip 2, got %#v", opts.Skip)
	}
	if opts.Sort != "name" || opts.Lookup != "*" {
		t.Errorf("unexpected sort/lookup: %#v %#v", opts.Sort, opts.Lookup)
	}
	if opts.Select == nil || opts.Or == nil {
		t.Errorf("expected select and or to be set")
	}
}

func TestGetByIDOptionsChain(t *testing.T) {
	opts := GetByID().SetLookup("*").SetSelect([]interface{}{"name"})
	if opts.Lookup != "*" || opts.Select == nil {
		t.Errorf("unexpected options: %#v", opts)
	}
}

func TestCountOptionsChain(t *testing.T) {
	opts := Count().SetWhere(WhereClause{"active": true}).SetOr([]interface{}{"a"})
	if opts.Where["active"] != true || opts.Or == nil {
		t.Errorf("unexpected options: %#v", opts)
	}
}

func TestUserOptionsChain(t *testing.T) {
	opts := User().SetLookup("*")
	if opts.Lookup != "*" {
		t.Errorf("unexpected options: %#v", opts)
	}
}
