package webfetch

import (
	"fmt"
	"testing"
)

func TestFetchText(t *testing.T) {
	// url := "https://x.com/idoubicc/status/2037356151357202629"
	url := "https://twitter.com/elonmusk"
	fetcher := &ChromeFetcher{Headless: true}
	text, err := fetcher.GetText(url)
	if err != nil {
		t.Fatalf("failed to fetch text: %v", err)
	}
	fmt.Println(text)
}
