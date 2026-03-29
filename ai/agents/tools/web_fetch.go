package tools

import (
	"encoding/json"
	"fmt"

	"github.com/chenyan/wheels/external/webfetch"
)

var (
	Fetcher webfetch.Fetcher
)

func InitWebFetch(headless bool) {
	Fetcher = &webfetch.ChromeFetcher{Headless: headless}
}

var WebFetchToolDef = Tool{
	Name:        "web_fetch",
	Description: "Fetch the contents of a given URL and return the text content.",
	InputSchema: GenerateSchema[WebFetchInput](),
	Function:    WebFetch,
}

type WebFetchInput struct {
	URL string `json:"url" jsonschema_description:"The URL to fetch."`
}

func WebFetch(input json.RawMessage, printMessage func(message string)) (string, error) {
	var webFetchInput WebFetchInput
	err := json.Unmarshal(input, &webFetchInput)
	if err != nil {
		return "", err
	}
	printMessage(fmt.Sprintf("Fetch(%s)", webFetchInput.URL))
	return Fetcher.GetText(webFetchInput.URL)
}
