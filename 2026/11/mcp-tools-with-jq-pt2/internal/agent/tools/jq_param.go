package tools

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/kellegous/poop"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"kellegous/jqmcp/internal/agent/api"
)

// AddToolsWithJQParam registers the plain tools with an optional jq_expression
// argument that transforms each tool's result.
func AddToolsWithJQParam(s *mcp.Server, a *api.API, counters *Counters) {
	addToolWithJQParam(s, findCitiesByNameTool(), newFindCitiesByNameFunc(a), counters,
		func(p *findCitiesByNameJQParams) (*findCitiesByNameParams, *string) {
			return &p.findCitiesByNameParams, p.JQExpression
		})
	addToolWithJQParam(s, findCitiesNearTool(), newFindCitiesNearFunc(a), counters,
		func(p *findCitiesNearJQParams) (*findCitiesNearParams, *string) {
			return &p.findCitiesNearParams, p.JQExpression
		})
	addToolWithJQParam(s, findStationsByNameTool(), newFindStationsByNameFunc(a), counters,
		func(p *findStationsByNameJQParams) (*findStationsByNameParams, *string) {
			return &p.findStationsByNameParams, p.JQExpression
		})
	addToolWithJQParam(s, findStationsNearTool(), newFindStationsNearFunc(a), counters,
		func(p *findStationsNearJQParams) (*findStationsNearParams, *string) {
			return &p.findStationsNearParams, p.JQExpression
		})
	addToolWithJQParam(s, getDailySummariesTool(), newGetDailySummariesFunc(a), counters,
		func(p *getDailySummariesJQParams) (*getDailySummariesParams, *string) {
			return &p.getDailySummariesParams, p.JQExpression
		})
}

type jqExpressionParam struct {
	JQExpression *string `json:"jq_expression,omitempty" jsonschema:"Always use jq_expression to select only the data needed to answer the question, even for a single record. Apply jq to this tool's structured JSON result to select fields, filter rows, or compute aggregates. The result field is an array of all jq outputs in order, even for a single value. Omit this argument only when the full result is needed."`
}

type findCitiesByNameJQParams struct {
	findCitiesByNameParams
	jqExpressionParam
}

type findCitiesNearJQParams struct {
	findCitiesNearParams
	jqExpressionParam
}

type findStationsByNameJQParams struct {
	findStationsByNameParams
	jqExpressionParam
}

type findStationsNearJQParams struct {
	findStationsNearParams
	jqExpressionParam
}

type getDailySummariesJQParams struct {
	getDailySummariesParams
	jqExpressionParam
}

func addToolWithJQParam[In, Out, WithJQ any](
	s *mcp.Server,
	tool *mcp.Tool,
	handler mcp.ToolHandlerFor[*In, *Out],
	counters *Counters,
	unpack func(*WithJQ) (*In, *string),
) {
	inputSchema := mustSchemaFor[WithJQ](nil)
	// The pointer distinguishes omission from an empty string in Go.
	expressionSchema := inputSchema.Properties["jq_expression"]
	expressionSchema.Type = "string"
	expressionSchema.Types = nil
	tool.InputSchema = inputSchema

	plainSchema, ok := tool.OutputSchema.(*jsonschema.Schema)
	if !ok {
		plainSchema = mustSchemaFor[Out](nil)
	}
	tool.OutputSchema = &jsonschema.Schema{
		Type:  "object",
		AnyOf: []*jsonschema.Schema{plainSchema, jqResultSchema()},
	}

	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, params *WithJQ) (*mcp.CallToolResult, any, error) {
		in, expr := unpack(params)
		if expr == nil {
			counters.addCall(false)
			return handler(ctx, req, in)
		}
		if strings.TrimSpace(*expr) == "" {
			return nil, nil, poop.New("jq_expression must be non-empty")
		}
		code, err := compileJQ(*expr)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}

		counters.addCall(true)
		res, out, err := handler(ctx, req, in)
		if err != nil || (res != nil && res.IsError) {
			return res, nil, poop.Chain(err)
		}

		data, err := json.Marshal(out)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}
		var input any
		if err := json.Unmarshal(data, &input); err != nil {
			return nil, nil, poop.Chain(err)
		}
		values, err := runJQ(ctx, code, input)
		if err != nil {
			return nil, nil, poop.Chain(err)
		}
		return res, &jqResult{Result: values}, nil
	})
}
