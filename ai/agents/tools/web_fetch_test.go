package tools

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestWebFetch_BlocksSSRFAndSchemes(t *testing.T) {
	oldAllow := AllowPrivateWebFetch
	oldFetcher := Fetcher
	defer func() {
		AllowPrivateWebFetch = oldAllow
		Fetcher = oldFetcher
	}()
	AllowPrivateWebFetch = false
	Fetcher = nil

	cases := []string{
		"file:///etc/passwd",
		"gopher://127.0.0.1:6379/_INFO",
		"http://127.0.0.1:8080/admin",
		"http://localhost/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]:8080/",
		"http://[::ffff:127.0.0.1]/",
		"http://10.0.0.1/",
		"http://100.64.0.1/",
		"http://192.168.1.1/",
	}
	for _, u := range cases {
		raw, _ := json.Marshal(WebFetchInput{URL: u})
		if _, err := WebFetch(context.Background(), raw, nil); err == nil {
			t.Errorf("expected %q to be blocked", u)
		}
	}

	if isBlockedAddr(netip.MustParseAddr("93.184.216.34")) {
		t.Fatal("public IP 93.184.216.34 should not be blocked")
	}
}

func TestWebFetch_NilFetcherFallsBackToSafeHTTPAndCapsSize(t *testing.T) {
	oldAllow := AllowPrivateWebFetch
	oldFetcher := Fetcher
	oldMax := WebFetchMaxBytes
	oldTransport := webFetchTransport
	defer func() {
		AllowPrivateWebFetch = oldAllow
		Fetcher = oldFetcher
		WebFetchMaxBytes = oldMax
		webFetchTransport = oldTransport
	}()

	Fetcher = nil
	AllowPrivateWebFetch = true
	WebFetchMaxBytes = 50
	webFetchTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/plain"}},
			Body:       io.NopCloser(strings.NewReader(strings.Repeat("x", 200))),
		}, nil
	})

	raw, _ := json.Marshal(WebFetchInput{URL: "https://example.com/page"})
	out, err := WebFetch(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("WebFetch failed: %v", err)
	}
	if !strings.HasPrefix(out, strings.Repeat("x", 50)) || !strings.Contains(out, "response truncated") {
		t.Fatalf("unexpected output: %q", out)
	}
}
