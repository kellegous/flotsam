package tools

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"kellegous/jqmcp/internal/noaa/ssodv2"
)

func TestAddToolsRegisters(t *testing.T) {
	// mcp.AddTool panics if a tool's schema cannot be built.
	AddPlainTools(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil), nil, &Counters{})
}

func TestDailySummariesOutputSchemaDescribesDayAsString(t *testing.T) {
	schema := mustSchemaFor[getDailySummariesResult](ssodv2.SchemaOptions())

	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}

	// Round-trip through JSON so that the value is exactly what clients see.
	var value any
	b, err := json.Marshal(&getDailySummariesResult{
		Summaries: []*ssodv2.DailySummary{{
			StationID: "USW00003812",
			Day:       ssodv2.NewDay(2023, time.January, 2),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &value); err != nil {
		t.Fatal(err)
	}

	if err := resolved.Validate(value); err != nil {
		t.Errorf("result %s does not validate against its schema: %v", b, err)
	}

	day := schema.Properties["summaries"].Items.Properties["day"]
	if day == nil || day.Type != "string" || day.Format != "date" {
		t.Errorf("Day schema = %+v, want a string with date format", day)
	}
}
