package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"kellegous/jqmcp/internal/noaa/ghcnd"
	"kellegous/jqmcp/internal/noaa/ssodv2"
)

func TestAddToolsWithJQParamRegisters(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	AddToolsWithJQParam(server, nil, &Counters{})

	err := withSession(t.Context(), server, func(session *mcp.ClientSession) error {
		list, err := session.ListTools(t.Context(), nil)
		if err != nil {
			return err
		}
		if len(list.Tools) != 5 {
			t.Errorf("registered %d tools, want 5", len(list.Tools))
		}
		for _, tool := range list.Tools {
			data, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return err
			}
			var schema jsonschema.Schema
			if err := json.Unmarshal(data, &schema); err != nil {
				return err
			}
			if property := schema.Properties["jq_expression"]; property == nil || property.Type != "string" {
				t.Errorf("%s: expected jq_expression string in %s", tool.Name, data)
			}
			for _, required := range schema.Required {
				if required == "jq_expression" {
					t.Errorf("%s: jq_expression is required", tool.Name)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestToolWithJQParamResults(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	calls := 0
	counters := &Counters{}
	addToolWithJQParam(server, getDailySummariesTool(),
		func(_ context.Context, _ *mcp.CallToolRequest, p *getDailySummariesParams) (*mcp.CallToolResult, *getDailySummariesResult, error) {
			calls++
			return nil, &getDailySummariesResult{Summaries: []*ssodv2.DailySummary{{
				StationID: ghcnd.StationID(p.StationID),
				Day:       ssodv2.NewDay(2023, time.January, 2),
			}}}, nil
		},
		counters,
		func(p *getDailySummariesJQParams) (*getDailySummariesParams, *string) {
			return &p.getDailySummariesParams, p.JQExpression
		},
	)

	err := withSession(t.Context(), server, func(session *mcp.ClientSession) error {
		for _, tt := range []struct {
			name string
			args map[string]any
			want string
			fail string
		}{
			{name: "omitted", want: `"day":"2023-01-02"`},
			{name: "one output", args: map[string]any{"jq_expression": ".summaries[0].station_id"}, want: `{"result":["USW00003812"]}`},
			{name: "multiple outputs", args: map[string]any{"jq_expression": ".summaries[0].day, null"}, want: `{"result":["2023-01-02",null]}`},
			{name: "no outputs", args: map[string]any{"jq_expression": "empty"}, want: `{"result":[]}`},
			{name: "blank", args: map[string]any{"jq_expression": " "}, fail: "jq_expression must be non-empty"},
			{name: "invalid", args: map[string]any{"jq_expression": ".["}, fail: "invalid jq expression"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				args := map[string]any{"station_id": "USW00003812", "from": "2023-01-02", "to": "2023-01-02"}
				for key, value := range tt.args {
					args[key] = value
				}
				before := calls
				result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_daily_summaries", Arguments: args})
				if err != nil {
					t.Fatal(err)
				}
				if tt.fail != "" {
					if !result.IsError || len(result.Content) == 0 {
						t.Fatalf("expected tool error, got %+v", result)
					}
					if content, ok := result.Content[0].(*mcp.TextContent); !ok || !strings.Contains(content.Text, tt.fail) {
						t.Errorf("expected %q in tool error, got %+v", tt.fail, result.Content[0])
					}
					if calls != before {
						t.Error("invalid expression reached the plain handler")
					}
					return
				}
				data, err := json.Marshal(result.StructuredContent)
				if err != nil {
					t.Fatal(err)
				}
				if result.IsError || !strings.Contains(string(data), tt.want) {
					t.Errorf("got %s, want %s", data, tt.want)
				}
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := counters.GetAndReset(), (CountersState{NumCalls: 4, NumCallsWithJQ: 3}); got != want {
		t.Errorf("counters = %+v, want %+v", got, want)
	}
}
