package renders

import (
	"bytes"
	"fmt"
	"testing"
)

func TestMarkdownToHTML(t *testing.T) {
	md := []byte("# Hello, world!")
	expected := []byte("<h1 id=\"hello-world\">Hello, world!</h1>\n")
	result := MarkdownToHTML(md)
	if !bytes.Equal(result, expected) {
		t.Errorf("Expected %s, but got %s", expected, result)
	}

	md = []byte("```go\nfmt.Println(\"Hello, world!\")\n```")
	expected = []byte("<pre><code class=\"language-go\">fmt.Println(&quot;Hello, world!&quot;)\n</code></pre>\n")
	result = MarkdownToHTML(md)
	if !bytes.Equal(result, expected) {
		t.Errorf("Expected %s, but got %s", expected, result)
	}

	// mathjax
	md = []byte("$$x = \\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a}$$")
	expected = []byte(`<p><span class="math display">\[x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}\]</span></p>`)
	result = MarkdownToHTML(md)
	fmt.Println(string(result))
	if !bytes.Equal(result, expected) {
		t.Errorf("Expected %s, but got %s", expected, result)
	}

	// mermaid
}
