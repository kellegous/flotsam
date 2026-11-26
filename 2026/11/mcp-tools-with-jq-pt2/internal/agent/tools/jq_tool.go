package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/itchyny/gojq"
	"github.com/kellegous/glue/fn"
	"github.com/kellegous/poop"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"kellegous/jqmcp/internal/agent/api"
)

const (
	// jqTimeout bounds how long a single jq expression may run.
	jqTimeout = 10 * time.Second

	// maxJQResultBytes bounds the size of the JSON-encoded jq outputs. The
	// point of this tool is to keep large payloads out of the model's
	// context, so an expression that doesn't narrow things down is an error.
	maxJQResultBytes = 64 * 1024
)

// toolCaller invokes a tool by name and returns its structured result as a
// JSON-decoded value (map[string]any, []any, float64, string, bool or nil).
type toolCaller func(ctx context.Context, name string, args any) (any, error)

// AddPlainWithJQTools registers the plain tools on s, along with a "jq" tool
// that can call any of them and filter the result with a jq expression.
func AddPlainWithJQTools(s *mcp.Server, a *api.API, counters *Counters) {
	AddPlainTools(s, a, counters)

	// The jq tool calls the plain tools through a separate server so that it
	// goes through the same argument and output validation a real client
	// would, and so that it can never call itself.
	inner := mcp.NewServer(&mcp.Implementation{Name: "jq-inner", Version: "1.0.0"}, nil)
	addPlainTools(inner, a, counters, true)

	mcp.AddTool(s, &mcp.Tool{
		Name:         "jq",
		Description:  newJQDescription(inner),
		Annotations:  newAnnotations("JQ"),
		OutputSchema: jqResultSchema(),
	}, newJQFunc(newInMemoryCaller(inner)))
}

func jqResultSchema() *jsonschema.Schema {
	// The MCP client expects an object schema for array items. A
	// description keeps the unconstrained schema from encoding as true.
	return &jsonschema.Schema{
		Type: "object",
		Properties: map[string]*jsonschema.Schema{
			"result": {
				Type:        "array",
				Items:       &jsonschema.Schema{Description: "Any JSON value"},
				Description: "Every output produced by the jq expression, in order",
			},
		},
		Required:             []string{"result"},
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
	}
}

// newJQDescription describes the jq tool and lists the tools it can call.
func newJQDescription(inner *mcp.Server) string {
	var sb strings.Builder
	sb.WriteString("Always use this tool to select only the data you need. " +
		"Call another tool and apply a jq expression to its result. " +
		"Use this instead of calling the tool directly when you only need part of a large result " +
		"(for example, filtering, projecting or aggregating a list). " +
		"The jq expression runs against the tool's structured result object. " +
		"The result is always an array containing every output the expression produced " +
		"(so `.items[]` yields one element per item, and `.count` yields a one-element array). " +
		"The jq tool cannot call itself.\n\nAvailable tools:\n\n")

	ctx, cancel := context.WithTimeout(context.Background(), jqTimeout)
	defer cancel()

	var tools []*mcp.Tool
	if err := withSession(ctx, inner, func(cs *mcp.ClientSession) error {
		res, err := cs.ListTools(ctx, nil)
		if err != nil {
			return err
		}
		tools = res.Tools
		return nil
	}); err != nil {
		// The description is advisory, so fail soft.
		return strings.TrimSpace(sb.String())
	}

	for _, tool := range tools {
		fmt.Fprintf(&sb, "- %s\n", tool.Name)
	}
	return sb.String()
}

// withSession connects an in-memory client to svr, runs f, and tears the
// session down again.
func withSession(
	ctx context.Context,
	svr *mcp.Server,
	f func(cs *mcp.ClientSession) error,
) (err error) {
	ct, st := mcp.NewInMemoryTransports()

	ss, err := svr.Connect(ctx, st, nil)
	if err != nil {
		return poop.Chain(err)
	}
	defer fn.WithCare(ss.Close, &err)

	client := mcp.NewClient(&mcp.Implementation{Name: "jq", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return poop.Chain(err)
	}
	defer fn.WithCare(cs.Close, &err)

	return f(cs)
}

// newInMemoryCaller returns a toolCaller that invokes tools on svr over an
// in-memory MCP transport.
func newInMemoryCaller(svr *mcp.Server) toolCaller {
	return func(ctx context.Context, name string, args any) (any, error) {
		var result any
		if err := withSession(ctx, svr, func(cs *mcp.ClientSession) (err error) {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      name,
				Arguments: args,
			})
			if err != nil {
				// Protocol-level errors (unknown tool, invalid arguments, ...)
				return err
			}
			result, err = structuredResult(res)
			return err
		}); err != nil {
			return nil, err
		}
		return result, nil
	}
}

// structuredResult extracts the JSON value a tool returned. Tool-level errors
// are converted to Go errors carrying the tool's own message.
func structuredResult(res *mcp.CallToolResult) (any, error) {
	if res.IsError {
		return nil, errors.New(textOf(res.Content, "tool returned an error"))
	}

	if res.StructuredContent != nil {
		return res.StructuredContent, nil
	}

	// Fall back to text content that holds JSON.
	text := textOf(res.Content, "")
	if text == "" {
		return nil, errors.New("tool returned no result")
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return nil, fmt.Errorf("tool result is not JSON: %w", err)
	}
	return v, nil
}

// textOf joins all text content blocks, or returns def if there are none.
func textOf(content []mcp.Content, def string) string {
	var parts []string
	for _, c := range content {
		if t, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, t.Text)
		}
	}
	if len(parts) == 0 {
		return def
	}
	return strings.Join(parts, "\n")
}

type jqParams struct {
	ToolName     string `json:"tool_name" jsonschema:"Name of the tool to call"`
	ToolArgs     any    `json:"tool_args" jsonschema:"Arguments to pass to the tool"`
	JQExpression string `json:"jq_expression" jsonschema:"JQ expression to apply to the tool result"`
}

type jqResult struct {
	Result []any `json:"result" jsonschema:"Every output produced by the JQ expression applied to the tool result, in order"`
}

func newJQFunc(
	call toolCaller,
) func(
	ctx context.Context,
	req *mcp.CallToolRequest,
	params *jqParams,
) (*mcp.CallToolResult, *jqResult, error) {
	return func(
		ctx context.Context,
		req *mcp.CallToolRequest,
		params *jqParams,
	) (*mcp.CallToolResult, *jqResult, error) {
		if params.ToolName == "" {
			return nil, nil, poop.New("tool_name must be non-empty")
		}

		if params.ToolName == "jq" {
			return nil, nil, poop.New("the jq tool cannot call itself")
		}

		if strings.TrimSpace(params.JQExpression) == "" {
			return nil, nil, poop.New("jq_expression must be non-empty")
		}

		// Parse the expression before calling the tool so that a typo
		// doesn't cost a (potentially expensive) tool call.
		code, err := compileJQ(params.JQExpression)
		if err != nil {
			return nil, nil, err
		}

		value, err := call(ctx, params.ToolName, params.ToolArgs)
		if err != nil {
			return nil, nil, fmt.Errorf("calling %s: %w", params.ToolName, err)
		}

		out, err := runJQ(ctx, code, value)
		if err != nil {
			return nil, nil, err
		}

		return nil, &jqResult{Result: out}, nil
	}
}

// compileJQ parses and compiles expr. No environment, module loader or input
// iterator is configured, so expressions can't read env vars, files or stdin.
func compileJQ(expr string) (*gojq.Code, error) {
	q, err := gojq.Parse(expr)
	if err != nil {
		return nil, fmt.Errorf("invalid jq expression: %w", err)
	}

	code, err := gojq.Compile(q)
	if err != nil {
		return nil, fmt.Errorf("invalid jq expression: %w", err)
	}

	return code, nil
}

// applyJQ runs expr against input and returns all of its outputs.
func applyJQ(ctx context.Context, expr string, input any) ([]any, error) {
	code, err := compileJQ(expr)
	if err != nil {
		return nil, err
	}
	return runJQ(ctx, code, input)
}

// runJQ runs code against input and returns all of its outputs. The result is
// never nil and is guaranteed to be JSON-encodable and within size limits.
func runJQ(ctx context.Context, code *gojq.Code, input any) ([]any, error) {
	ctx, cancel := context.WithTimeout(ctx, jqTimeout)
	defer cancel()

	out := make([]any, 0, 1)
	iter := code.RunWithContext(ctx, input)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}

		if err, ok := v.(error); ok {
			var halt *gojq.HaltError
			if errors.As(err, &halt) && halt.ExitCode() == 0 {
				break
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, fmt.Errorf("jq expression timed out after %s", jqTimeout)
			}
			return nil, fmt.Errorf("jq error: %w", err)
		}

		out = append(out, v)
	}

	// Outputs such as NaN can't be encoded as JSON, and oversized outputs
	// defeat the purpose of the tool, so check both here.
	b, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("jq output is not valid JSON: %w", err)
	}
	if len(b) > maxJQResultBytes {
		return nil, fmt.Errorf(
			"jq output is %d bytes, which exceeds the limit of %d bytes; "+
				"use a more selective expression",
			len(b),
			maxJQResultBytes)
	}

	return out, nil
}
