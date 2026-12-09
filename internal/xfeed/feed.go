// Package xfeed reads recent public posts from X's free embed timeline.
package xfeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Post is one original post from an account's public timeline.
type Post struct {
	ID, Author, Text                string
	CreatedAt                       time.Time
	Likes, Replies, Reposts, Quotes int
}

var nextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__" type="application/json">(.*?)</script>`)

// Client fetches timelines. It needs no API key.
type Client struct {
	http    *http.Client
	baseURL string
}

func NewClient() *Client {
	return &Client{
		http:    &http.Client{Timeout: 20 * time.Second},
		baseURL: "https://syndication.twitter.com/srv/timeline-profile/screen-name/",
	}
}

// Recent returns the account's original posts, skipping replies and reposts.
func (c *Client) Recent(ctx context.Context, account string) ([]Post, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+url.PathEscape(account), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching @%s timeline: %w", account, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.Header.Get("x-rate-limit-remaining") == "0" {
		return nil, fmt.Errorf("fetching @%s timeline: X embed feed rate limit hit; wait about 15 minutes or list fewer accounts", account)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching @%s timeline: HTTP %d", account, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(string(body), "Rate limit exceeded") {
		return nil, fmt.Errorf("fetching @%s timeline: X embed feed rate limit hit; wait about 15 minutes or list fewer accounts", account)
	}
	return parse(body, account)
}

func parse(page []byte, account string) ([]Post, error) {
	m := nextData.FindSubmatch(page)
	if m == nil {
		return nil, errors.New("timeline page has no embedded data; X may have changed the embed format")
	}
	var data struct {
		Props struct {
			PageProps struct {
				Timeline struct {
					Entries []struct {
						Type    string
						Content struct {
							Tweet *struct {
								IDStr           string          `json:"id_str"`
								CreatedAt       string          `json:"created_at"`
								FullText        string          `json:"full_text"`
								FavoriteCount   int             `json:"favorite_count"`
								ReplyCount      int             `json:"reply_count"`
								RetweetCount    int             `json:"retweet_count"`
								QuoteCount      int             `json:"quote_count"`
								InReplyTo       string          `json:"in_reply_to_status_id_str"`
								RetweetedStatus json.RawMessage `json:"retweeted_status"`
							}
						}
					}
				}
			}
		}
	}
	if err := json.Unmarshal(m[1], &data); err != nil {
		return nil, fmt.Errorf("decoding @%s timeline: %w", account, err)
	}
	var posts []Post
	for _, e := range data.Props.PageProps.Timeline.Entries {
		t := e.Content.Tweet
		if e.Type != "tweet" || t == nil || t.InReplyTo != "" || len(t.RetweetedStatus) > 0 {
			continue
		}
		created, err := time.Parse(time.RubyDate, t.CreatedAt)
		if err != nil {
			continue
		}
		posts = append(posts, Post{
			ID: t.IDStr, Author: account, Text: t.FullText, CreatedAt: created,
			Likes: t.FavoriteCount, Replies: t.ReplyCount, Reposts: t.RetweetCount, Quotes: t.QuoteCount,
		})
	}
	return posts, nil
}
