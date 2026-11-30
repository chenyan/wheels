package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/chenyan/wheels/external/webfetch"
	"golang.org/x/net/publicsuffix"
)

var (
	Fetcher webfetch.Fetcher

	// WebFetchTimeout caps HTTP requests performed by WebFetch.
	WebFetchTimeout = 30 * time.Second
	// WebFetchMaxBytes caps HTTP response body read in memory (default 2MiB).
	WebFetchMaxBytes int64 = 2 * 1024 * 1024
	// AllowPrivateWebFetch disables SSRF private/loopback IP blocking when set to true (default false).
	AllowPrivateWebFetch = false

	// webFetchTransport allows tests to inject an in-memory http.RoundTripper.
	webFetchTransport http.RoundTripper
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

var (
	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")
	benchPrefix = netip.MustParsePrefix("198.18.0.0/15")
)

func isBlockedAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		addr.IsInterfaceLocalMulticast() {
		return true
	}
	if addr.Is4() {
		if cgnatPrefix.Contains(addr) || benchPrefix.Contains(addr) {
			return true
		}
	}
	return false
}

func validateFetchURL(ctx context.Context, rawURL string, allowPrivate bool) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("web_fetch: url must be provided")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("web_fetch: invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("web_fetch: unsupported scheme %q (only http and https are allowed)", u.Scheme)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return nil, errors.New("web_fetch: url host is required")
	}
	if allowPrivate {
		return u, nil
	}
	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".internal") {
		return nil, fmt.Errorf("web_fetch: blocked host %q", host)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if isBlockedAddr(ip) {
			return nil, fmt.Errorf("web_fetch: blocked non-public IP %s", ip)
		}
		return u, nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("web_fetch: resolve host %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("web_fetch: host %q resolved to no addresses", host)
	}
	for _, addr := range addrs {
		if isBlockedAddr(addr) {
			return nil, fmt.Errorf("web_fetch: host %q resolves to blocked address %s", host, addr)
		}
	}
	return u, nil
}

func newSafeHTTPClient(timeout time.Duration, allowPrivate bool) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	var transport http.RoundTripper = webFetchTransport
	if transport == nil {
		dialer := &net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
			Control: func(_, address string, _ syscall.RawConn) error {
				if allowPrivate {
					return nil
				}
				host, _, err := net.SplitHostPort(address)
				if err != nil {
					return err
				}
				addr, err := netip.ParseAddr(host)
				if err != nil {
					return fmt.Errorf("web_fetch: invalid resolved IP %q", host)
				}
				if isBlockedAddr(addr) {
					return fmt.Errorf("web_fetch: blocked connection to non-public IP %s", addr)
				}
				return nil
			},
		}
		transport = &http.Transport{
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
			MaxIdleConns:          10,
		}
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("web_fetch: stopped after 10 redirects")
			}
			_, err := validateFetchURL(req.Context(), req.URL.String(), allowPrivate)
			return err
		},
	}
}

func WebFetch(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().WebFetch(ctx, input, onData)
}

func (tb *Toolbox) WebFetch(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var webFetchInput WebFetchInput
	err := json.Unmarshal(input, &webFetchInput)
	if err != nil {
		return "", err
	}
	url_ := strings.TrimSpace(webFetchInput.URL)
	emitData(onData, fmt.Sprintf("Fetch(%s)", url_))

	timeout := tb.cfg.WebFetchTimeout
	if timeout <= 0 {
		timeout = WebFetchTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	u, err := validateFetchURL(runCtx, url_, tb.cfg.AllowPrivateWebFetch)
	if err != nil {
		return "", err
	}

	shouldUseAPI := false
	hostname := u.Hostname()
	root, err := publicsuffix.EffectiveTLDPlusOne(hostname)
	if err != nil {
		root = hostname
	}
	suffix := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
	if CurlRoots.Contains(root) || CurlHostnames.Contains(hostname) || strings.HasPrefix(hostname, "api.") || (suffix != "" && CurlSuffixes.Contains(suffix)) {
		shouldUseAPI = true
	}

	if shouldUseAPI || tb.cfg.Fetcher == nil {
		return curl(runCtx, u.String(), timeout, tb.cfg.WebFetchMaxBytes, tb.cfg.AllowPrivateWebFetch)
	}
	return tb.cfg.Fetcher.GetText(u.String())
}

func curl(ctx context.Context, rawURL string, timeout time.Duration, maxBytes int64, allowPrivate bool) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to build request for %s: %w", rawURL, err)
	}
	resp, err := newSafeHTTPClient(timeout, allowPrivate).Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch url: %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("failed to fetch url: %s: HTTP %d", rawURL, resp.StatusCode)
	}

	limit := maxBytes
	if limit <= 0 {
		limit = 2 * 1024 * 1024
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return "", fmt.Errorf("failed to read response from %s: %w", rawURL, err)
	}
	truncated := int64(len(body)) > limit
	if truncated {
		body = body[:limit]
	}

	ct := resp.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(ct)
	if err == nil && isHTMLContentType(mediaType) {
		extracted, extractErr := webfetch.ExtractContent(string(body))
		if extractErr != nil {
			return "", extractErr
		}
		if truncated {
			extracted += "\n... (response truncated)\n"
		}
		return extracted, nil
	}
	text := string(body)
	if truncated {
		text += "\n... (response truncated)\n"
	}
	return text, nil
}

func isHTMLContentType(mediaType string) bool {
	return mediaType == "text/html" || mediaType == "application/xhtml+xml"
}
