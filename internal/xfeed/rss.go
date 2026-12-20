package xfeed

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// RSS reads a news feed as posts with no engagement data. Their IDs start with
// "rss:" so they are never quoted on X.
func (c *Client) RSS(ctx context.Context, source, feedURL string) ([]Post, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching %s RSS: %w", source, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching %s RSS: HTTP %d", source, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseRSS(body, source)
}

func parseRSS(body []byte, source string) ([]Post, error) {
	var feed struct {
		Items []struct {
			Title       string `xml:"title"`
			GUID        string `xml:"guid"`
			Link        string `xml:"link"`
			PubDate     string `xml:"pubDate"`
			Description string `xml:"description"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("decoding %s RSS: %w", source, err)
	}
	var posts []Post
	for _, item := range feed.Items {
		created, err := parsePubDate(item.PubDate)
		if err != nil {
			continue
		}
		id := strings.TrimSpace(item.GUID)
		if id == "" {
			id = strings.TrimSpace(item.Link)
		}
		summary := strings.Join(strings.Fields(html.UnescapeString(htmlTag.ReplaceAllString(item.Description, " "))), " ")
		if len(summary) > 400 {
			summary = summary[:400]
		}
		text := strings.TrimSpace(item.Title)
		if summary != "" {
			text += "\n" + summary
		}
		posts = append(posts, Post{ID: "rss:" + id, Author: source, Text: text, CreatedAt: created})
	}
	return posts, nil
}

// parsePubDate accepts numeric offsets ("+0000") and zone names ("GMT"), which feeds mix.
func parsePubDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	created, err := time.Parse(time.RFC1123Z, raw)
	if err != nil {
		created, err = time.Parse(time.RFC1123, raw)
	}
	return created, err
}
