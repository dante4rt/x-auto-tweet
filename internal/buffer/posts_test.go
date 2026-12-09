package buffer

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPublish(t *testing.T) {
	c := NewClient("test-key")
	requests := 0
	c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		if got := req.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("Authorization = %q", got)
		}
		var body struct {
			Query     string
			Variables struct {
				Input struct {
					ChannelID, Text, Mode, SchedulingType string
					AIAssisted, NeedsApproval             bool
				}
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		input := body.Variables.Input
		if !strings.Contains(body.Query, "createPost") || input.ChannelID != "channel" ||
			input.Text != "Market note. 👀" || input.Mode != "shareNow" ||
			input.SchedulingType != "automatic" || !input.AIAssisted || input.NeedsApproval {
			return nil, errors.New("unexpected Buffer publish request")
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"data":{"createPost":{"post":{"id":"post-id"}}}}`)),
		}, nil
	})
	id, err := c.Publish(t.Context(), "channel", "Market note. 👀", true)
	if err != nil || id != "post-id" || requests != 1 {
		t.Fatalf("Publish() = %q, %v, %d requests", id, err, requests)
	}
}

func TestPublishQuote(t *testing.T) {
	c := NewClient("test-key")
	c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Variables struct {
				Input struct {
					ChannelID string
					Text      *string
					Metadata  struct {
						Twitter struct {
							Retweet struct{ ID, Comment string }
						}
					}
				}
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		in := body.Variables.Input
		rt := in.Metadata.Twitter.Retweet
		if in.ChannelID != "channel" || in.Text != nil || rt.ID != "123" || rt.Comment != "my take" {
			return nil, errors.New("unexpected Buffer quote request")
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"data":{"createPost":{"post":{"id":"quote-id"}}}}`)),
		}, nil
	})
	id, err := c.PublishQuote(t.Context(), "channel", "123", "my take", true, false)
	if err != nil || id != "quote-id" {
		t.Fatalf("PublishQuote() = %q, %v", id, err)
	}
	if _, err := c.PublishQuote(t.Context(), "channel", "", "my take", true, false); err == nil {
		t.Fatal("PublishQuote() accepted an empty tweet ID")
	}
}
