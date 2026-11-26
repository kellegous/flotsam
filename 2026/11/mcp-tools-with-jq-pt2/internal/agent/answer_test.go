package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestAnswerWrapsArraySchema(t *testing.T) {
	a, err := newAnswer(&jsonschema.Schema{
		Type:  "array",
		Items: &jsonschema.Schema{Type: "string"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := a.Declaration().InputSchema.Type; got != "object" {
		t.Fatalf("input schema type = %q, want object", got)
	}

	for _, in := range []string{`["a"]`, `{}`, `{"answer":[1]}`, `{"answer":["a"],"x":1}`} {
		if _, err := a.Call(context.Background(), []byte(in)); err == nil {
			t.Fatalf("expected error for %s", in)
		}
	}

	if _, err := a.Call(context.Background(), []byte(`{"answer":["a","b"]}`)); err != nil {
		t.Fatal(err)
	}

	v, ok := a.Value()
	if !ok {
		t.Fatal("value should be set")
	}
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 || arr[0] != "a" {
		t.Fatalf("unexpected unwrapped value %#v", v)
	}
}

func TestAnswerCall(t *testing.T) {
	schema := &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"count": {Type: "integer"},
		},
		Required: []string{"count"},
	}

	a, err := newAnswer(schema)
	if err != nil {
		t.Fatal(err)
	}

	if a.Declaration().Name != "submit_answer" {
		t.Fatalf("unexpected name %q", a.Declaration().Name)
	}

	if _, ok := a.Value(); ok {
		t.Fatal("value should not be set initially")
	}

	for _, in := range []string{
		`{"count":3}`, // not wrapped
		`{}`,
		`{"answer":{}}`,
		`{"answer":{"count":"x"}}`,
		`not json`,
	} {
		if _, err := a.Call(context.Background(), []byte(in)); err == nil {
			t.Fatalf("expected error for %s", in)
		} else {
			t.Logf("%s => %v", in, err)
		}
		if _, ok := a.Value(); ok {
			t.Fatalf("value should not be set after invalid input %s", in)
		}
	}

	if _, err := a.Call(context.Background(), []byte(`{"answer":{"count":3}}`)); err != nil {
		t.Fatal(err)
	}

	v, ok := a.Value()
	if !ok {
		t.Fatal("value should be set")
	}
	if got := v.(map[string]any)["count"]; got != float64(3) {
		t.Fatalf("unexpected value %v", got)
	}

	if _, err := a.Call(context.Background(), []byte(`{"answer":{"count":"x"}}`)); err == nil ||
		!strings.Contains(err.Error(), "schema") {
		t.Fatalf("expected schema error, got %v", err)
	}
	if v2, _ := a.Value(); v2.(map[string]any)["count"] != float64(3) {
		t.Fatal("invalid call should not overwrite value")
	}
}
