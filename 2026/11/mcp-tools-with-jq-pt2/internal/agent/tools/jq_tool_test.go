package tools

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAddPlainWithJQToolsRegisters(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	AddPlainWithJQTools(server, nil, &Counters{})

	err := withSession(t.Context(), server, func(session *mcp.ClientSession) error {
		list, err := session.ListTools(t.Context(), nil)
		if err != nil {
			return err
		}
		for _, tool := range list.Tools {
			if tool.Name != "jq" {
				continue
			}
			encoded, err := json.Marshal(tool.OutputSchema)
			if err != nil {
				return err
			}
			// The agent's MCP client drops the tool if items is a boolean.
			var schema struct {
				Properties map[string]struct {
					Type  string
					Items map[string]any
				}
			}
			if err := json.Unmarshal(encoded, &schema); err != nil {
				return err
			}
			result := schema.Properties["result"]
			if result.Type != "array" || result.Items == nil {
				t.Errorf("expected an array with an object schema for items, got %s", encoded)
			}
			return nil
		}
		t.Error("jq missing from tools/list")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestJQDescriptionListsInnerTools(t *testing.T) {
	inner := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	AddPlainTools(inner, nil, &Counters{})

	description := newJQDescription(inner)
	_, available, ok := strings.Cut(description, "\n\nAvailable tools:\n\n")
	if !ok {
		t.Fatal("description does not list available tools")
	}

	err := withSession(t.Context(), inner, func(session *mcp.ClientSession) error {
		list, err := session.ListTools(t.Context(), nil)
		if err != nil {
			return err
		}
		var want strings.Builder
		for _, tool := range list.Tools {
			want.WriteString("- ")
			want.WriteString(tool.Name)
			want.WriteByte('\n')
		}
		if available != want.String() {
			t.Errorf("available tools = %q, want %q", available, want.String())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestApplyJQ(t *testing.T) {
	input := map[string]any{
		"cities": []any{
			map[string]any{"name": "Austin", "pop": 1.0},
			map[string]any{"name": "Dallas", "pop": 2.0},
		},
	}

	tests := []struct {
		name string
		expr string
		want []any
	}{
		{"path", ".cities[0].name", []any{"Austin"}},
		{"multiple outputs", ".cities[].name", []any{"Austin", "Dallas"}},
		{"aggregate", "[.cities[].pop] | add", []any{3.0}},
		{"no outputs", ".cities[] | select(.pop > 5)", []any{}},
		{"null output", ".missing", []any{nil}},
		{"halt", "1, halt, 2", []any{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := applyJQ(context.Background(), tt.expr, input)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestApplyJQErrors(t *testing.T) {
	tests := []struct {
		name string
		expr string
		want string
	}{
		{"syntax", ".[", "invalid jq expression"},
		{"runtime", `error("boom")`, "boom"},
		{"type", ".a | keys", "jq error"},
		{"nan", "nan", "not valid JSON"},
		{"too big", `[range(100000)] | map(tostring)`, "exceeds the limit"},
		{"no env", "$ENV | length", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := applyJQ(context.Background(), tt.expr, map[string]any{"a": 1.0})
			if tt.want == "" {
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestApplyJQHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := applyJQ(ctx, "[range(1000000000)] | length", nil); err == nil {
		t.Error("expected an error from a cancelled context")
	}
}

// stubServer builds a server with one tool that succeeds and one that fails.
func stubServer() *mcp.Server {
	type in struct {
		N int `json:"n"`
	}
	type out struct {
		Items []int `json:"items"`
	}

	s := mcp.NewServer(&mcp.Implementation{Name: "stub", Version: "0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "count"},
		func(ctx context.Context, req *mcp.CallToolRequest, p *in) (*mcp.CallToolResult, *out, error) {
			items := make([]int, 0, p.N)
			for i := range p.N {
				items = append(items, i)
			}
			return nil, &out{Items: items}, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "fail"},
		func(ctx context.Context, req *mcp.CallToolRequest, p *in) (*mcp.CallToolResult, *out, error) {
			return nil, nil, errors.New("something went wrong")
		})
	return s
}

func TestJQEndToEnd(t *testing.T) {
	f := newJQFunc(newInMemoryCaller(stubServer()))

	t.Run("success", func(t *testing.T) {
		_, res, err := f(context.Background(), nil, &jqParams{
			ToolName:     "count",
			ToolArgs:     map[string]any{"n": 4},
			JQExpression: "[.items[] | select(. % 2 == 0)]",
		})
		if err != nil {
			t.Fatal(err)
		}
		want := []any{[]any{0.0, 2.0}}
		if !reflect.DeepEqual(res.Result, want) {
			t.Errorf("got %#v, want %#v", res.Result, want)
		}
	})

	t.Run("tool error", func(t *testing.T) {
		_, _, err := f(context.Background(), nil, &jqParams{
			ToolName:     "fail",
			ToolArgs:     map[string]any{"n": 1},
			JQExpression: ".",
		})
		if err == nil || !strings.Contains(err.Error(), "something went wrong") {
			t.Errorf("err = %v, want the tool's message", err)
		}
	})

	t.Run("invalid args", func(t *testing.T) {
		_, _, err := f(context.Background(), nil, &jqParams{
			ToolName:     "count",
			ToolArgs:     map[string]any{"n": "not a number"},
			JQExpression: ".",
		})
		if err == nil {
			t.Error("expected a validation error")
		}
	})

	t.Run("unknown tool", func(t *testing.T) {
		_, _, err := f(context.Background(), nil, &jqParams{
			ToolName:     "nope",
			JQExpression: ".",
		})
		if err == nil {
			t.Error("expected an error for an unknown tool")
		}
	})

	t.Run("bad expression skips the tool call", func(t *testing.T) {
		called := false
		g := newJQFunc(func(context.Context, string, any) (any, error) {
			called = true
			return nil, nil
		})
		_, _, err := g(context.Background(), nil, &jqParams{ToolName: "count", JQExpression: ".["})
		if err == nil || called {
			t.Errorf("err = %v, called = %v; want an error without a tool call", err, called)
		}
	})

	t.Run("cannot call itself", func(t *testing.T) {
		_, _, err := f(context.Background(), nil, &jqParams{ToolName: "jq", JQExpression: "."})
		if err == nil {
			t.Error("expected an error")
		}
	})
}

func TestJQToolCounters(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	counters := &Counters{}
	AddPlainWithJQTools(server, nil, counters)

	err := withSession(t.Context(), server, func(session *mcp.ClientSession) error {
		for _, tt := range []struct {
			name string
			call *mcp.CallToolParams
			want CountersState
		}{
			{"direct call", &mcp.CallToolParams{Name: "find_cities_by_name", Arguments: map[string]any{"query": ""}}, CountersState{NumCalls: 1}},
			{"delegated call", &mcp.CallToolParams{Name: "jq", Arguments: jqParams{
				ToolName: "find_cities_by_name", ToolArgs: map[string]any{"query": ""}, JQExpression: ".",
			}}, CountersState{NumCalls: 1, NumCallsWithJQ: 1}},
			{"unknown tool", &mcp.CallToolParams{Name: "jq", Arguments: jqParams{
				ToolName: "unknown", ToolArgs: map[string]any{}, JQExpression: ".",
			}}, CountersState{}},
			{"invalid expression", &mcp.CallToolParams{Name: "jq", Arguments: jqParams{
				ToolName: "find_cities_by_name", ToolArgs: map[string]any{"query": ""}, JQExpression: ".[",
			}}, CountersState{}},
		} {
			t.Run(tt.name, func(t *testing.T) {
				result, err := session.CallTool(t.Context(), tt.call)
				if err != nil {
					t.Fatal(err)
				}
				if !result.IsError {
					t.Fatal("expected tool error")
				}
				if got := counters.GetAndReset(); got != tt.want {
					t.Errorf("counters = %+v, want %+v", got, tt.want)
				}
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
