package webfetch

import (
	"bytes"
	"fmt"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/chenyan/wheels/external/agentbrowser"
	"github.com/chenyan/wheels/external/chrome"
	"github.com/chenyan/wheels/external/cloudflare/browser"
)

const (
	FetcherTypeCF      = "cf"
	FetcherTypeBrowser = "browser"
	FetcherTypeChrome  = "chrome"
)

type Fetcher interface {
	GetHTML(url string) (string, error)
	GetText(url string) (string, error)
}

type CFBrowserFetcher struct {
	cf *browser.Client
}

type ChromeFetcher struct {
	Headless bool
}

type AgentBrowserFetcher struct{}

func NewCFBrowserFetcherFromEnv() *CFBrowserFetcher {
	return &CFBrowserFetcher{
		cf: browser.NewClientWithEnv(),
	}
}

func (f *CFBrowserFetcher) GetHTML(url string) (string, error) {
	return f.cf.GetBrowserHTML(url)
}

func (f *CFBrowserFetcher) GetText(url string) (string, error) {
	html, err := f.GetHTML(url)
	if err != nil {
		return "", err
	}
	return ExtractContent(html)
}

func (f *AgentBrowserFetcher) GetHTML(url string) (string, error) {
	return agentbrowser.FetchHTML(url)
}

func (f *AgentBrowserFetcher) GetText(url string) (string, error) {
	html, err := f.GetHTML(url)
	if err != nil {
		return "", err
	}
	return ExtractContent(html)
}

func (f *ChromeFetcher) GetHTML(url string) (string, error) {
	return chrome.Fetch(url, f.Headless)
}

func (f *ChromeFetcher) GetText(url string) (string, error) {
	html, err := f.GetHTML(url)
	if err != nil {
		return "", err
	}
	return ExtractContent(html)
}

func ExtractContent(html string) (string, error) {
	article, err := readability.FromReader(strings.NewReader(html), nil)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = article.RenderText(&buf)
	if err != nil {
		return "", fmt.Errorf("extract text: %w", err)
	}
	return buf.String(), nil
}
