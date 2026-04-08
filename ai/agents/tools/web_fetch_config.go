package tools

import "github.com/chenyan/wheels/collections"

var (
	CurlHostnames = collections.NewSetOf("api.github.com", "wttr.in")
	CurlRoots     = collections.NewSetOf("github.io", "wikipedia.org")
	CurlSuffixes  = collections.NewSetOf("html", "htm", "md", "json", "txt", "shtml", "xml")
)
