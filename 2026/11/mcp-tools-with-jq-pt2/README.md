# Filtering MCP Tools with jq (continued)

Companion code for [Filtering MCP Tools with jq (continued)](https://kellegous.com/j/2026/11/27/filtering-mcp-tools-with-jq-pt2/). The experiment tests whether agents can use jq to trim MCP tool responses before they enter the model's context, reducing input tokens while preserving answer accuracy.

The agent answers historical weather questions using NOAA's GHCNd station metadata and SSOD v2 daily summaries, with GeoNames data for city lookup. The same weather tools are available under three strategies.

| Strategy   | How it works                                                                                              |
| ---------- | --------------------------------------------------------------------------------------------------------- |
| `plain`    | Returns the full tool response as the baseline.                                                           |
| `jq-param` | Adds an optional `jq_expression` argument to each tool and applies it before returning the response.      |
| `jq-tool`  | Adds a separate `jq` tool that invokes a named tool with the supplied arguments and filters its response. |

For example, when looking up nearby weather stations, the agent can ask for just the station IDs. The Go server evaluates the expressions with gojq, so running the experiment requires no separate jq installation.

## Run a prompt

Build with Go 1.27.4 and Make. The examples use OpenAI, so set `OPENAI_API_KEY` in your environment. To use Anthropic, set `ANTHROPIC_API_KEY` and pass `--model anthropic:`.

```sh
make
bin/agentctl run --model openai: --tool-strategy jq-param \
  'What was the highest daily maximum temperature at Phoenix Sky Harbor International Airport in July 2023?'
```

The agent downloads large NOAA SSOD v2 daily summary archives as needed and caches them in `data/`. To download the NOAA station list and all supported years of daily summaries up front, run `bin/agentctl download`. A full download puts about 3.4 GB of data in `data/`.

To preload a single year, run `bin/agentctl download 2023`. Use `--data-dir` to select a different cache directory.

## Compare the strategies

[`prompts.json`](prompts.json) contains 20 weather questions with answer schemas and expected results. Run the same set under each strategy with the same model.

```sh
for strategy in plain jq-param jq-tool; do
  bin/agentctl run-prompts --model openai: --tool-strategy "$strategy" \
    < prompts.json > "results-$strategy.json" || break
done
```

Each JSON result includes the submitted answer, whether it matched the expected answer, token usage, and counts of total tool calls and calls that used jq.

The filtering implementations are in [`internal/agent/tools`](internal/agent/tools). Run the Go tests with `make test`.
