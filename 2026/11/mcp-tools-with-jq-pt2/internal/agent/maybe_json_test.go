package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func fromLines(lines ...string) string {
	return strings.Join(lines, "\n")
}

func TestMaybeJSONFromContent(t *testing.T) {
	type Expected struct {
		Value  MaybeJSON
		JSON   string
		Format string
	}
	tests := []struct {
		name     string
		input    string
		Expected Expected
	}{
		{
			name:  "nested object with whitespace",
			input: " \n{\"items\":[1,{\"ok\":true}]}\t",
			Expected: Expected{
				Value: MaybeJSON{Content: []byte(" \n{\"items\":[1,{\"ok\":true}]}\t"), IsJSON: true},
				JSON:  `{"items":[1,{"ok":true}]}`,
				Format: fromLines(
					`{`,
					`  "items": [`,
					`    1,`,
					`    {`,
					`      "ok": true`,
					`    }`,
					`  ]`,
					`}`,
				),
			},
		},
		{
			name:  "empty array",
			input: `[]`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`[]`), IsJSON: true},
				JSON:   `[]`,
				Format: `[]`,
			},
		},
		{
			name:  "JSON string",
			input: `"hello\nworld"`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`"hello\nworld"`), IsJSON: true},
				JSON:   `"hello\nworld"`,
				Format: `"hello\nworld"`,
			},
		},
		{
			name:  "large number",
			input: `9007199254740993`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`9007199254740993`), IsJSON: true},
				JSON:   `9007199254740993`,
				Format: `9007199254740993`,
			},
		},
		{
			name:  "boolean",
			input: `false`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`false`), IsJSON: true},
				JSON:   `false`,
				Format: `false`,
			},
		},
		{
			name:  "null",
			input: `null`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`null`), IsJSON: true},
				JSON:   `null`,
				Format: `null`,
			},
		},
		{
			name:  "plain text with escapes",
			input: "hello\n\"café\"\\",
			Expected: Expected{
				Value: MaybeJSON{Content: []byte("hello\n\"café\"\\"), IsJSON: false},
				JSON:  `"hello\n\"café\"\\"`,
				Format: fromLines(
					`hello`,
					`"café"\`,
				),
			},
		},
		{
			name:  "truncated JSON",
			input: `{"items":[1`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`{"items":[1`), IsJSON: false},
				JSON:   `"{\"items\":[1"`,
				Format: `{"items":[1`,
			},
		},
		{
			name:  "multiple values",
			input: `true false`,
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(`true false`), IsJSON: false},
				JSON:   `"true false"`,
				Format: `true false`,
			},
		},
		{
			name:  "whitespace only",
			input: " \n\t",
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(" \n\t"), IsJSON: false},
				JSON:   `" \n\t"`,
				Format: fromLines(" ", "\t"),
			},
		},
		{
			name:  "empty",
			input: "",
			Expected: Expected{
				Value:  MaybeJSON{Content: []byte(""), IsJSON: false},
				JSON:   `""`,
				Format: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, constructor := range []struct {
				name string
				make func() MaybeJSON
			}{
				{"string", func() MaybeJSON { return maybeJSONFromString(tt.input) }},
				{"bytes", func() MaybeJSON { return maybeJSONFromBytes([]byte(tt.input)) }},
			} {
				t.Run(constructor.name, func(t *testing.T) {
					got := constructor.make()
					want := string(tt.Expected.Value.Content)
					if content := string(got.Content); content != want {
						t.Errorf("Content = %q, want %q", content, want)
					}
					if got.IsJSON != tt.Expected.Value.IsJSON {
						t.Errorf("isJSON = %t, want %t", got.IsJSON, tt.Expected.Value.IsJSON)
					}
					if formatted := got.Format(); formatted != tt.Expected.Format {
						t.Errorf("Format() = %q, want %q", formatted, tt.Expected.Format)
					}

					for _, value := range []any{got, &got} {
						encoded, err := json.Marshal(value)
						if err != nil {
							t.Errorf("json.Marshal(%T): %v", value, err)
							continue
						}
						if string(encoded) != tt.Expected.JSON {
							t.Errorf("json.Marshal(%T) = %q, want %q", value, encoded, tt.Expected.JSON)
						}
					}
				})
			}
		})
	}
}

func TestMaybeJSONUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantRaw string
	}{
		{"object with whitespace", " \n{ \"key\" : [1, 2] }\t", `{ "key" : [1, 2] }`},
		{"string literal", `"hello\nworld"`, `"hello\nworld"`},
		{"null replaces existing content", `null`, `null`},
		{"truncated object", `{"key":`, ""},
		{"trailing value", `{} []`, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := maybeJSONFromString("previous text")
			input := []byte(tt.input)
			err := json.Unmarshal(input, &got)
			if tt.wantRaw == "" {
				if err == nil {
					t.Fatal("json.Unmarshal accepted invalid JSON")
				}
				if string(got.Content) != "previous text" || got.IsJSON {
					t.Errorf("invalid input changed the receiver to %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("json.Unmarshal: %v", err)
			}

			clear(input)
			if string(got.Content) != tt.wantRaw || !got.IsJSON {
				t.Errorf("after clearing input, Content = %q, isJSON = %t, want %q, true",
					got.Content, got.IsJSON, tt.wantRaw)
			}
		})
	}
}
