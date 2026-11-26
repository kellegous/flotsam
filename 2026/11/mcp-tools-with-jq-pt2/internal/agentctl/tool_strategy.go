package agentctl

import (
	"github.com/kellegous/poop"

	"kellegous/jqmcp/internal/agent/api"
	"kellegous/jqmcp/internal/agent/tools"
	"kellegous/jqmcp/internal/mcp"
)

type toolStrategy string

const (
	toolStrategyPlain   toolStrategy = "plain"
	toolStrategyJQTool  toolStrategy = "jq-tool"
	toolStrategyJQParam toolStrategy = "jq-param"
)

func (s *toolStrategy) Set(v string) error {
	if !toolStrategy(v).isValid() {
		return poop.Newf("invalid tool strategy: %s", v)
	}
	*s = toolStrategy(v)
	return nil
}

func (s toolStrategy) Type() string {
	return "tool-strategy"
}

func (s toolStrategy) isValid() bool {
	return s == toolStrategyPlain ||
		s == toolStrategyJQTool ||
		s == toolStrategyJQParam
}

func (s toolStrategy) MCPPath() string {
	return "/" + string(s)
}

func (s toolStrategy) String() string {
	return string(s)
}

func registerToolStrategies(ms *mcp.Server, a *api.API, counters *tools.Counters) {
	tools.AddPlainTools(ms.NewMCP(toolStrategyPlain.MCPPath()), a, counters)
	tools.AddPlainWithJQTools(ms.NewMCP(toolStrategyJQTool.MCPPath()), a, counters)
	tools.AddToolsWithJQParam(ms.NewMCP(toolStrategyJQParam.MCPPath()), a, counters)
}
