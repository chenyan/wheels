package chrome

import (
	"fmt"
	"os"
	"testing"
)

func TestExtractTwitterFeed(t *testing.T) {
	html, err := os.ReadFile("elonmusk.html")
	if err != nil {
		t.Fatalf("failed to read elonmusk.html: %s", err)
	}
	posts, err := ExtractTwitterFeed(string(html))
	if err != nil {
		t.Fatalf("failed to extract twitter feed: %s", err)
	}
	fmt.Println(posts)
}

func TestExtractTwitterPost(t *testing.T) {
	html, err := os.ReadFile("idoubicc.html")
	if err != nil {
		t.Fatalf("failed to read idoubicc.html: %s", err)
	}
	post, err := ExtractTwitterPost(string(html))
	if err != nil {
		t.Fatalf("failed to extract twitter post: %s", err)
	}
	fmt.Println(post.Content)
	fmt.Println(post.Author)
	fmt.Println(post.Timestamp)
}
