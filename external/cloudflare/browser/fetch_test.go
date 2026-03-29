package browser

import (
	"fmt"
	"testing"

	"github.com/joho/godotenv"
)

func TestGetBrowserMarkdown(t *testing.T) {
	godotenv.Load()
	client := NewClientWithEnv()
	markdown, err := client.GetBrowserMarkdown("https://duckduckgo.com/?origin=funnel_home_website&t=h_&q=golang")
	if err != nil {
		t.Fatalf("failed to get browser markdown: %v", err)
	}
	fmt.Println(markdown)
	t.Log(markdown)
}
