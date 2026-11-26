package agentctl

import (
	"fmt"
	"iter"
	"net/http"
	"os"
	"strings"

	"github.com/kellegous/poop"
	"trpc.group/trpc-go/trpc-agent-go/model"
	"trpc.group/trpc-go/trpc-agent-go/model/anthropic"
	"trpc.group/trpc-go/trpc-agent-go/model/openai"
	"trpc.group/trpc-go/trpc-agent-go/model/openai/sdkv3/responses"
)

const (
	anthropicApiKeyEnv    = "ANTHROPIC_API_KEY"
	anthropicDefaultModel = "claude-sonnet-5-5"
	openaiApiKeyEnv       = "OPENAI_API_KEY"
	openaiDefaultModel    = "gpt-6.2-sol"
	localDefaultModel     = "qwen3.8:27b "
)

var defaultModel = func() Model {
	mod, err := parseModel("")
	if err != nil {
		poop.HitFan(err)
	}
	return Model{
		Model: mod,
		val:   "local:",
	}
}()

type Model struct {
	model.Model
	val string
}

func (m *Model) Set(v string) error {
	mod, err := parseModel(v)
	if err != nil {
		return err
	}
	*m = *mod
	return nil
}

func (m *Model) String() string {
	return m.val
}

func (m *Model) Type() string {
	return "provider:options"
}

func parseModel(v string) (*Model, error) {
	if v == "" {
		m, err := fromLocal("")
		if err != nil {
			return nil, poop.Chain(err)
		}
		return &Model{
			Model: m,
			val:   v,
		}, nil
	}

	prov, opts, ok := strings.Cut(v, ":")
	if !ok {
		return nil, fmt.Errorf("invalid model %q: missing ':'", v)
	}

	opts = strings.TrimSpace(opts)
	switch strings.TrimSpace(prov) {
	case "anthropic":
		m, err := fromAnthropic(opts)
		if err != nil {
			return nil, poop.Chain(err)
		}
		return &Model{
			Model: m,
			val:   v,
		}, nil
	case "openai":
		m, err := fromOpenAI(opts)
		if err != nil {
			return nil, poop.Chain(err)
		}
		return &Model{
			Model: m,
			val:   v,
		}, nil
	case "local":
		m, err := fromLocal(opts)
		if err != nil {
			return nil, poop.Chain(err)
		}
		return &Model{
			Model: m,
			val:   v,
		}, nil
	}
	return nil, fmt.Errorf("invalid model %q: unknown provider %q", v, prov)
}

func fromAnthropic(v string) (model.Model, error) {
	cfg := struct {
		model   string
		apiKey  string
		baseURL string
		debug   bool
	}{
		model:  anthropicDefaultModel,
		apiKey: os.Getenv(anthropicApiKeyEnv),
	}

	for opt, err := range parseOptions(v) {
		if err != nil {
			return nil, poop.Chain(err)
		}
		switch opt.key {
		case "model":
			cfg.model = opt.val
		case "api-key":
			cfg.apiKey = opt.val
		case "base-url":
			cfg.baseURL = opt.val
		case "debug":
			cfg.debug, err = opt.AsBool()
			if err != nil {
				return nil, poop.Chain(err)
			}
		default:
			return nil, poop.Newf("anthropic:invalid option: unknown key %q", opt.key)
		}
	}

	if cfg.apiKey == "" {
		return nil, poop.New("anthropic:apiKey is required")
	}

	opts := []anthropic.Option{anthropic.WithAPIKey(cfg.apiKey)}

	if cfg.baseURL != "" {
		opts = append(opts, anthropic.WithBaseURL(cfg.baseURL))
	}

	if cfg.debug {
		opts = append(opts, anthropic.WithHTTPClientOptions(
			model.WithHTTPClientTransport(&debugTransport{next: http.DefaultTransport}),
		))
	}

	return anthropic.New(cfg.model, opts...), nil
}

func fromOpenAI(v string) (model.Model, error) {
	cfg := struct {
		model   string
		apiKey  string
		baseURL string
		debug   bool
	}{
		model:  openaiDefaultModel,
		apiKey: os.Getenv(openaiApiKeyEnv),
	}

	for opt, err := range parseOptions(v) {
		if err != nil {
			return nil, poop.Chain(err)
		}
		switch opt.key {
		case "model":
			cfg.model = opt.val
		case "api-key":
			cfg.apiKey = opt.val
		case "base-url":
			cfg.baseURL = opt.val
		case "debug":
			cfg.debug, err = opt.AsBool()
			if err != nil {
				return nil, poop.Chain(err)
			}
		default:
			return nil, poop.Newf("openai:invalid option: unknown key %q", opt.key)
		}
	}

	if cfg.apiKey == "" {
		return nil, poop.New("openai:apiKey is required")
	}

	opts := []responses.Option{responses.WithAPIKey(cfg.apiKey)}

	if cfg.baseURL != "" {
		opts = append(opts, responses.WithBaseURL(cfg.baseURL))
	}

	if cfg.debug {
		opts = append(opts, responses.WithHTTPClientOptions(
			model.WithHTTPClientTransport(&debugTransport{next: http.DefaultTransport}),
		))
	}

	return responses.New(cfg.model, opts...), nil
}

func fromLocal(v string) (model.Model, error) {
	cfg := struct {
		model   string
		apiKey  string
		baseURL string
		debug   bool
	}{
		model:   localDefaultModel,
		apiKey:  "ollama",
		baseURL: "http://127.0.0.1:11434/v1",
	}

	for opt, err := range parseOptions(v) {
		if err != nil {
			return nil, poop.Chain(err)
		}
		switch opt.key {
		case "model":
			cfg.model = opt.val
		case "api-key":
			cfg.apiKey = opt.val
		case "base-url":
			cfg.baseURL = opt.val
		case "debug":
			cfg.debug, err = opt.AsBool()
			if err != nil {
				return nil, poop.Chain(err)
			}
		}
	}

	opts := []openai.Option{
		openai.WithAPIKey(cfg.apiKey),
		openai.WithBaseURL(cfg.baseURL)}

	if cfg.debug {
		opts = append(opts, openai.WithHTTPClientOptions(
			model.WithHTTPClientTransport(&debugTransport{next: http.DefaultTransport}),
		))
	}

	return openai.New(cfg.model, opts...), nil
}

type option struct {
	key string
	val string
}

func (o *option) AsBool() (bool, error) {
	switch strings.ToLower(o.val) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean value %q", o.val)
	}
}

func parseOptions(opts string) iter.Seq2[option, error] {
	return func(yield func(option, error) bool) {
		opts := strings.TrimSpace(opts)
		if opts == "" {
			return
		}

		for part := range strings.SplitSeq(opts, ",") {
			part = strings.TrimSpace(part)
			key, val, ok := strings.Cut(part, "=")
			if !ok {
				if !yield(option{}, fmt.Errorf("invalid option %q: missing '='", part)) {
					return
				}
				continue
			}
			if key == "" {
				if !yield(option{}, fmt.Errorf("invalid option %q: key cannot be empty", part)) {
					return
				}
				continue
			}
			if !yield(option{key: key, val: val}, nil) {
				return
			}
		}
	}
}
