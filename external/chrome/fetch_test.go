package chrome

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAbs(t *testing.T) {
}

func TestFetch(t *testing.T) {
	url := "https://twitter.com/elonmusk"

	html, err := Fetch(url, true)
	if err != nil {
		errMsg := err.Error()
		if strings.Contains(errMsg, "unexpected HTTP response status: 403") ||
			strings.Contains(errMsg, "failed to modify wsURL") ||
			strings.Contains(errMsg, "/json/version failed: status 404") ||
			strings.Contains(errMsg, "/json failed: status 404") ||
			strings.Contains(errMsg, "connection refused") ||
			strings.Contains(errMsg, "i/o timeout") ||
			strings.Contains(errMsg, "chrome failed to start") {
			t.Skipf("chrome not reachable in current environment: %v", err)
		}
		t.Fatalf("Failed to fetch: %v", err)
	}
	if html == "" {
		t.Fatal("expected non-empty html")
	}

	// write html to file
	os.WriteFile("elonmusk.html", []byte(html), 0644)
	// open by browser
	exec.Command("open", "elonmusk.html").Run()
}

func TestFetch2(t *testing.T) {
	url := "https://x.com/idoubicc/status/2037356151357202629"

	html, err := Fetch(url, true)
	if err != nil {
		t.Fatalf("failed to fetch: %v", err)
	}
	fmt.Println(html)
	// write html to file
	os.WriteFile("idoubicc.html", []byte(html), 0644)
	// open by browser
	exec.Command("open", "idoubicc.html").Run()
}
