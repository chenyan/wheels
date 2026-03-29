package duckgo

import (
	"errors"
	"fmt"

	"github.com/chenyan/wheels/external/webfetch"
	"github.com/chenyan/wheels/funcs/seqs"
)

const (
	BaseURL = "https://html.duckduckgo.com/html/?q=%s"
)

var (
	fetcher webfetch.Fetcher
)

func Init(fetcherType string, headless bool) {
	switch fetcherType {
	case webfetch.FetcherTypeChrome:
		fetcher = &webfetch.ChromeFetcher{Headless: headless}
	case webfetch.FetcherTypeCF:
		fetcher = webfetch.NewCFBrowserFetcherFromEnv()
	case webfetch.FetcherTypeBrowser:
		fetcher = &webfetch.AgentBrowserFetcher{}
	default:
		panic(fmt.Sprintf("unknown fetcher type: %s", fetcherType))
	}
}

func Query(query string, n int) ([]SearchResult, error) {
	if fetcher == nil || query == "" {
		return nil, errors.New("fetcher or query is empty")
	}

	url := fmt.Sprintf(BaseURL, query)
	html, err := fetcher.GetHTML(url)
	if err != nil {
		return nil, err
	}
	rs, err := ParseStaticResult(html)
	if err != nil {
		return nil, err
	}
	rs = seqs.Filter(rs, func(r SearchResult) bool {
		return !r.IsAd
	})
	if n > 0 {
		rs = seqs.Slice(rs, 0, n)
	}
	return rs, nil
}
