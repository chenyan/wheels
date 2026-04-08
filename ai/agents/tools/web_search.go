package tools

import (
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
	duckgo.Init(SearchFetcherType, headless) // would panic if env vars are not set
	Headless = headless
	return Tool{
		Name:        "web_search",
		Description: fmt.Sprintf("Search the duckduckgo for information. Default n(number of results) is %d.", n),
		InputSchema: GenerateSchema[WebSearchInput](),
		Function:    WebSearch,
	}
}

type WebSearchInput struct {
	Query string `json:"query" jsonschema_description:"The query to search for."`
	N     int    `json:"n" jsonschema_description:"The number of results to return."`
}

func WebSearch(input json.RawMessage, onData func(data string)) (string, error) {
	var webSearchInput WebSearchInput
	err := json.Unmarshal(input, &webSearchInput)
	if err != nil {
		return "", err
	}
	onData(fmt.Sprintf("Search(%s)", webSearchInput.Query))
	results, err := duckgo.Query(webSearchInput.Query, webSearchInput.N)
	if err != nil {
		return "", err
	}
	sb := strings.Builder{}
	for _, result := range results {
		line := fmt.Sprintf("%s. %s", result.Title, result.URL)
		onData(line)
		sb.WriteString(line + "\n")
	}
	return sb.String(), nil
}
