package buffer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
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

func TestPublishPostAttachesMedia(t *testing.T) {
	type asset struct {
		Image struct{ URL string }
	}
	var got [][]asset
	c := NewClient("test-key")
	c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Variables struct {
				Input struct{ Assets []asset }
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		got = append(got, body.Variables.Input.Assets)
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"data":{"createPost":{"post":{"id":"post-id"}}}}`)),
		}, nil
	})
	const gif = "https://static.klipy.com/x.gif"
	if _, err := c.PublishPost(t.Context(), "channel", "take", gif, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PublishPost(t.Context(), "channel", "take", "", true, false); err != nil {
		t.Fatal(err)
	}
	if len(got[0]) != 1 || got[0][0].Image.URL != gif {
		t.Errorf("with media: assets = %+v, want one image with %s", got[0], gif)
	}
	if len(got[1]) != 0 {
		t.Errorf("without media: assets = %+v, want none", got[1])
	}
}

func TestFindChannelAfterHandleRename(t *testing.T) {
	c := NewClient("test-key")
	c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		reply := `{"data":{"account":{"organizations":[{"id":"org"}]}}}`
		if strings.Contains(string(body), "ChannelsInput") {
			reply = `{"data":{"channels":[
				{"id":"li","name":"someone","service":"linkedin"},
				{"id":"x","name":"new_name","service":"twitter","externalLink":"https://x.com/new_name"}]}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})

	if id, err := c.FindChannel(t.Context(), "@NEW_NAME"); err != nil || id != "x" {
		t.Fatalf("FindChannel(new handle) = %q, %v", id, err)
	}
	// Posting to another account by guess would be worse than not posting.
	id, err := c.FindChannel(t.Context(), "old_name")
	if err == nil || id != "" {
		t.Fatalf("FindChannel(old handle) = %q, %v; want an error", id, err)
	}
	for _, want := range []string{"@old_name", "@new_name", "BUFFER_HANDLE"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
	if strings.Contains(err.Error(), "someone") {
		t.Errorf("error %q lists a channel that is not on X", err)
	}
}

func TestPublishPostWhenMediaFails(t *testing.T) {
	const gif = "https://static.klipy.com/x.gif"
	tests := []struct {
		name, media string
		status      int
		reply       string
		wantCalls   int
		wantErr     bool
	}{
		{"rejected media falls back to text", gif, 200, `{"data":{"createPost":{"__typename":"InvalidInputError","message":"bad image"}}}`, 2, false},
		{"invalid media input falls back to text", gif, 400, ``, 2, false},
		// The post may exist after these errors, so a second call could duplicate it.
		{"unexpected error is not repeated", gif, 200, `{"data":{"createPost":{"__typename":"UnexpectedError","message":"oops"}}}`, 1, true},
		{"legacy API error is not repeated", gif, 200, `{"data":{"createPost":{"__typename":"RestProxyError","message":"oops"}}}`, 1, true},
		{"server error is not repeated", gif, 502, ``, 1, true},
		{"rejected text is not repeated", "", 200, `{"data":{"createPost":{"__typename":"InvalidInputError","message":"bad text"}}}`, 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := NewClient("test-key")
			c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				body, err := io.ReadAll(req.Body)
				if err != nil {
					return nil, err
				}
				status, reply := tt.status, tt.reply
				if tt.media != "" && !strings.Contains(string(body), gif) {
					status, reply = 200, `{"data":{"createPost":{"post":{"id":"text-id"}}}}`
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply))}, nil
			})
			id, err := c.PublishPost(t.Context(), "channel", "take", tt.media, true, false)
			if calls != tt.wantCalls || (err != nil) != tt.wantErr || (!tt.wantErr && id != "text-id") {
				t.Fatalf("PublishPost() = %q, %v after %d calls", id, err, calls)
			}
		})
	}
}

func TestPublishReportsWhetherThePostMayExist(t *testing.T) {
	created := func(typename string) string {
		return `{"data":{"createPost":{"__typename":"` + typename + `","message":"no"}}}`
	}
	failed := func(errs string) string { return `{"data":null,"errors":[` + errs + `]}` }
	tests := []struct {
		name        string
		status      int
		reply       string
		err         error
		wantUnknown bool
	}{
		{"timeout", 0, "", context.DeadlineExceeded, true},
		{"connection never opened", 0, "", &net.OpError{Op: "dial", Err: errors.New("refused")}, false},
		{"connection lost", 0, "", &net.OpError{Op: "read", Err: errors.New("reset")}, true},
		{"server error", 502, "", nil, true},
		{"rate limited", 429, "", nil, false},
		{"bad key", 401, "", nil, false},
		{"unreadable reply", 200, "<html>", nil, true},
		{"missing post ID", 200, `{"data":{"createPost":{"__typename":"PostActionSuccess"}}}`, nil, true},
		{"unexpected error", 200, created("UnexpectedError"), nil, true},
		{"limit reached", 200, created("LimitReachedError"), nil, false},
		{"invalid input", 200, created("InvalidInputError"), nil, false},
		{"UNAUTHORIZED", 200, failed(`{"extensions":{"code":"UNAUTHORIZED"}}`), nil, false},
		{"FORBIDDEN", 200, failed(`{"path":["createPost"],"extensions":{"code":"FORBIDDEN"}}`), nil, false},
		{"NOT_FOUND", 200, failed(`{"extensions":{"code":"NOT_FOUND"}}`), nil, false},
		{"RATE_LIMIT_EXCEEDED", 200, failed(`{"extensions":{"code":"RATE_LIMIT_EXCEEDED"}}`), nil, false},
		{"UNEXPECTED", 200, failed(`{"extensions":{"code":"UNEXPECTED"}}`), nil, true},
		{"no error code", 200, failed(`{"message":"oops"}`), nil, true},
		{"refusal mixed with a fault", 200, failed(`{"extensions":{"code":"FORBIDDEN"}},{"extensions":{"code":"UNEXPECTED"}}`), nil, true},
		{"created post cannot be read back", 200, failed(`{"path":["createPost","post","id"],"extensions":{"code":"FORBIDDEN"}}`), nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewClient("test-key")
			c.http.Transport = transportFunc(func(*http.Request) (*http.Response, error) {
				if tt.err != nil {
					return nil, tt.err
				}
				return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.reply))}, nil
			})
			_, err := c.Publish(t.Context(), "channel", "take", true)
			if err == nil || errors.Is(err, ErrOutcomeUnknown) != tt.wantUnknown {
				t.Fatalf("Publish() error = %v, want unknown outcome = %v", err, tt.wantUnknown)
			}
		})
	}
}
