package utils

import "testing"

func TestMarshalScalars(t *testing.T) {
	cases := []struct {
		name string
		in   map[string]interface{}
		want string
	}{
		{"string", map[string]interface{}{"name": "Ega"}, "name=Ega"},
		{"integer", map[string]interface{}{"n": 10}, "n=10"},
		{"float", map[string]interface{}{"score": 3.5}, "score=3.5"},
		{"boolean", map[string]interface{}{"active": true}, "active=true"},
		{"null", map[string]interface{}{"x": nil}, "x="},
		{"escaped key", map[string]interface{}{"$limit": 10}, "%24limit=10"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Marshal(tc.in)
			if err != nil {
				t.Fatalf("Marshal returned error: %v", err)
			}
			if got != tc.want {
				t.Errorf("Marshal(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestMarshalNestedOperator(t *testing.T) {
	got, err := Marshal(map[string]interface{}{
		"number": map[string]interface{}{"$gte": 10},
	})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}
	if got != "number[%24gte]=10" {
		t.Errorf("unexpected query: %q", got)
	}
}

func TestMarshalArray(t *testing.T) {
	got, err := Marshal(map[string]interface{}{
		"$select": []interface{}{"name", "notes"},
	})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}
	want := "%24select[]=name&%24select[]=notes"
	if got != want {
		t.Errorf("Marshal = %q, want %q", got, want)
	}
}

func TestMarshalArrayOfMaps(t *testing.T) {
	got, err := Marshal(map[string]interface{}{
		"$or": []interface{}{
			map[string]interface{}{"name": "Ega"},
			map[string]interface{}{"name": "John"},
		},
	})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}
	want := "%24or[][name]=Ega&%24or[][name]=John"
	if got != want {
		t.Errorf("Marshal = %q, want %q", got, want)
	}
}

func TestMarshalFromStruct(t *testing.T) {
	type filter struct {
		Ne string `json:"$ne"`
	}

	got, err := Marshal(map[string]interface{}{"name": filter{Ne: "Ega"}})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}
	if got != "name[%24ne]=Ega" {
		t.Errorf("Marshal = %q, want name[%%24ne]=Ega", got)
	}
}

func TestMarshalEmpty(t *testing.T) {
	got, err := Marshal(nil)
	if err != nil || got != "" {
		t.Errorf("Marshal(nil) = (%q, %v), want (\"\", nil)", got, err)
	}

	got, err = Marshal(map[string]interface{}{})
	if err != nil || got != "" {
		t.Errorf("Marshal(empty) = (%q, %v), want (\"\", nil)", got, err)
	}
}

func TestMarshalUnsupportedTypeReturnsError(t *testing.T) {
	_, err := Marshal(map[string]interface{}{"bad": func() {}})
	if err == nil {
		t.Fatal("expected an error for an unsupported value type")
	}
}
