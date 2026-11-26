package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/kellegous/poop"
	"trpc.group/trpc-go/trpc-agent-go/tool"
)

const submitAnswerToolName = "submit_answer"

var _ tool.CallableTool = (*answer)(nil)

// answer is a tool.CallableTool that lets the model submit its final answer.
// The submitted value must conform to the schema; otherwise the call fails
// with an error describing the violation and the value is left unchanged.
//
// Function tool parameters must be a JSON Schema of type "object", so the
// answer schema is always wrapped: the model submits {"answer": <value>} and
// the value is unwrapped before being stored.
type answer struct {
	schema   *jsonschema.Schema
	resolved *jsonschema.Resolved
	decl     *tool.Declaration

	lock  sync.Mutex
	value any
	set   bool
}

const wrappedAnswerKey = "answer"

// wrapSchema nests schema under a single required property of an object
// schema. Definitions are hoisted to the new root so "#/$defs/..." references
// continue to resolve.
func wrapSchema(schema *jsonschema.Schema) *jsonschema.Schema {
	inner := *schema
	defs := inner.Defs
	inner.Defs = nil

	return &jsonschema.Schema{
		Type:                 "object",
		Properties:           map[string]*jsonschema.Schema{wrappedAnswerKey: &inner},
		Required:             []string{wrappedAnswerKey},
		AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
		Defs:                 defs,
	}
}

func newAnswer(
	schema *jsonschema.Schema,
) (*answer, error) {
	wrappedSchema := wrapSchema(schema)

	resolved, err := wrappedSchema.Resolve(nil)
	if err != nil {
		return nil, poop.Chain(err)
	}

	// tool.Schema is a different type than jsonschema.Schema, so go through
	// JSON to translate the schema for the model.
	b, err := json.Marshal(wrappedSchema)
	if err != nil {
		return nil, poop.Chain(err)
	}

	var inputSchema tool.Schema
	if err := json.Unmarshal(b, &inputSchema); err != nil {
		return nil, poop.Chain(err)
	}

	return &answer{
		schema:   schema,
		resolved: resolved,
		decl: &tool.Declaration{
			Name:        submitAnswerToolName,
			Description: "Submit the final answer to the current task. The answer must conform to the input schema.",
			InputSchema: &inputSchema,
			OutputSchema: &tool.Schema{
				Type: "object",
				Properties: map[string]*tool.Schema{
					"ok": {Type: "boolean"},
				},
				Required: []string{"ok"},
			},
		},
	}, nil
}

func (a *answer) GetValue() any {
	a.lock.Lock()
	defer a.lock.Unlock()
	return a.value
}

// Declaration implements tool.Tool.
func (a *answer) Declaration() *tool.Declaration {
	return a.decl
}

type answerResult struct {
	Ok bool `json:"ok"`
}

// Call implements tool.CallableTool. If jsonArgs conforms to the schema, it
// becomes the answer's value. Otherwise, an error describing how the input
// violates the schema is returned.
func (a *answer) Call(ctx context.Context, jsonArgs []byte) (any, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(jsonArgs))
	if err := dec.Decode(&v); err != nil {
		return nil, poop.Newf("answer is not valid JSON: %v", err)
	}

	if err := a.resolved.Validate(v); err != nil {
		return nil, poop.Newf("answer does not conform to schema: %v", err)
	}

	// Validation guarantees v is an object with the wrapper key.
	v = v.(map[string]any)[wrappedAnswerKey]

	a.lock.Lock()
	defer a.lock.Unlock()

	a.value = v
	a.set = true

	return &answerResult{Ok: true}, nil
}

// Value returns the submitted answer and whether one has been submitted.
func (a *answer) Value() (any, bool) {
	a.lock.Lock()
	defer a.lock.Unlock()
	return a.value, a.set
}
