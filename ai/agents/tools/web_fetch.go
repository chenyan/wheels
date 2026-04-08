package tools

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"strings"

	"github.com/chenyan/wheels/external/webfetch"
	"github.com/chenyan/wheels/httpx/reqs"
	"golang.org/x/net/publicsuffix"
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

func WebFetch(input json.RawMessage, onData func(data string)) (string, error) {
	var webFetchInput WebFetchInput
	err := json.Unmarshal(input, &webFetchInput)
	if err != nil {
		return "", err
	}
	url_ := webFetchInput.URL
	onData(fmt.Sprintf("Fetch(%s)", url_))
	u, err := url.Parse(url_)
	if err != nil {
		return "", err
	}

	shouldUseAPI := false
	// if url starts with `api.` then use `httpx.Get` to fetch the url
	hostname := u.Hostname()
	root, err := publicsuffix.EffectiveTLDPlusOne(hostname)
	suffix := strings.Split(url_, ".")[len(strings.Split(url_, "."))-1]
	if err != nil {
		root = hostname
	}
	if CurlRoots.Contains(root) || CurlHostnames.Contains(hostname) || strings.HasPrefix(hostname, "api.") || CurlSuffixes.Contains(suffix) {
		shouldUseAPI = true
	}

	if shouldUseAPI {
		return curl(url_)
	}
	return Fetcher.GetText(url_)
}

func curl(url string) (string, error) {
	r := reqs.Get(url)
	if r.Error != nil {
		return "", fmt.Errorf("failed to fetch url: %s: %w", url, r.Error)
	}
	defer r.Close()

	ct := r.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return r.Text()
	}

	if isHTMLContentType(mediaType) {
		html, err := r.Text()
		if err != nil {
			return "", err
		}
		return webfetch.ExtractContent(html)
	}
	return r.Text()
}

func isHTMLContentType(mediaType string) bool {
	return mediaType == "text/html" || mediaType == "application/xhtml+xml"
}
