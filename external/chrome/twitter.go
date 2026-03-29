package chrome

import (
	"errors"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type TwitterPost struct {
	ID        string
	Content   string
	Author    string
	Timestamp time.Time
}

func ExtractTwitterFeed(html string) ([]TwitterPost, error) {
	html = strings.TrimSpace(html)
	if html == "" {
		return nil, errors.New("empty html")
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}

	posts := make([]TwitterPost, 0)
	seen := make(map[string]struct{})

	doc.Find(`article[data-testid="tweet"]`).Each(func(_ int, s *goquery.Selection) {
		id, ts := extractTweetIDAndTime(s)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}

		content := strings.TrimSpace(s.Find(`div[data-testid="tweetText"]`).First().Text())
		content = strings.Join(strings.Fields(content), " ")

		author := strings.TrimSpace(s.Find(`div[data-testid="User-Name"]`).First().Find("span").First().Text())
		if author == "" {
			author = extractAuthorFromStatusLink(s)
		}

		posts = append(posts, TwitterPost{
			ID:        id,
			Content:   content,
			Author:    author,
			Timestamp: ts,
		})
	})

	return posts, nil
}

func extractTweetIDAndTime(s *goquery.Selection) (string, time.Time) {
	var (
		id  string
		ts  time.Time
		got bool
	)

	s.Find(`a[href*="/status/"]`).EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, ok := a.Attr("href")
		if !ok {
			return true
		}
		candidateID := parseTweetIDFromHref(href)
		if candidateID == "" {
			return true
		}

		id = candidateID
		if datetime, ok := a.Find("time").Attr("datetime"); ok {
			if parsed, err := time.Parse(time.RFC3339, datetime); err == nil {
				ts = parsed
				got = true
			}
		}
		return false
	})

	if !got {
		if datetime, ok := s.Find("time").First().Attr("datetime"); ok {
			if parsed, err := time.Parse(time.RFC3339, datetime); err == nil {
				ts = parsed
			}
		}
	}

	return id, ts
}

func parseTweetIDFromHref(href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return ""
	}

	idx := strings.Index(href, "/status/")
	if idx < 0 {
		return ""
	}
	rest := href[idx+len("/status/"):]
	rest = strings.TrimLeft(rest, "/")
	if rest == "" {
		return ""
	}

	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c < '0' || c > '9' {
			rest = rest[:i]
			break
		}
	}
	return rest
}

func extractAuthorFromStatusLink(s *goquery.Selection) string {
	var author string
	s.Find(`a[href*="/status/"]`).EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, ok := a.Attr("href")
		if !ok {
			return true
		}
		idx := strings.Index(href, "/status/")
		if idx <= 0 {
			return true
		}
		path := strings.Trim(strings.SplitN(href[:idx], "?", 2)[0], "/")
		if path == "" || strings.Contains(path, "/") {
			return true
		}
		author = path
		return false
	})
	return author
}

func ExtractTwitterPost(html string) (TwitterPost, error) {
	posts, err := ExtractTwitterFeed(html)
	if err != nil {
		return TwitterPost{}, err
	}
	if len(posts) == 0 {
		return TwitterPost{}, errors.New("no twitter post found")
	}

	// For tweet detail pages we usually only have one article; if multiple are
	// present (e.g. quoted/related tweets), pick the first with meaningful text.
	for _, post := range posts {
		if post.ID != "" && strings.TrimSpace(post.Content) != "" {
			return post, nil
		}
	}

	return posts[0], nil
}
