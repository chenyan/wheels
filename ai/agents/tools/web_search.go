package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chenyan/wheels/external/duckgo"
	"github.com/chenyan/wheels/external/webfetch"
)

var (
	SearchFetcherType = webfetch.FetcherTypeChrome
	Headless          = true
)

func GenerateWebSearchToolDef(n int, headless bool) Tool {
	if n <= 0 {
		n = 5
	}
	duckgo.Init(SearchFetcherType, headless)
	Headless = headless
	defaultN := n
	return Tool{
		Name:        "web_search",
		Description: fmt.Sprintf("Search the duckduckgo for information. Default n(number of results) is %d.", defaultN),
		InputSchema: GenerateSchema[WebSearchInput](),
		Function: func(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
			return webSearchWithDefault(ctx, input, defaultN, onData)
		},
	}
}

type WebSearchInput struct {
	Query string `json:"query" jsonschema_description:"The query to search for."`
	N     int    `json:"n,omitempty" jsonschema_description:"The number of results to return."`
}

func WebSearch(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	return webSearchWithDefault(ctx, input, 5, onData)
}

func webSearchWithDefault(ctx context.Context, input json.RawMessage, defaultN int, onData func(data string)) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	var webSearchInput WebSearchInput
	err := json.Unmarshal(input, &webSearchInput)
	if err != nil {
		return "", err
	}
	n := webSearchInput.N
	if n <= 0 {
		n = defaultN
	}
	emitData(onData, fmt.Sprintf("Search(%s)", webSearchInput.Query))
	results, err := duckgo.Query(webSearchInput.Query, n)
	if err != nil {
		return "", err
	}
	sb := strings.Builder{}
	for _, result := range results {
		line := fmt.Sprintf("%s. %s", result.Title, result.URL)
		emitData(onData, line)
		sb.WriteString(line + "\n")
	}
	return sb.String(), nil
}
