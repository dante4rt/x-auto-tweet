package buffer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testGIF = "https://static.klipy.com/a/x.gif"

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

// fakeBuffer answers the calls around createPost, which it hands to onPost.
type fakeBuffer struct {
	uploadStatus int
	uploadReply  string
	uploadErr    error
	assetStates  []string // one per poll, "" for an asset that is not found
	polls        int
	onPost       func(body string) *http.Response
}

func (f *fakeBuffer) RoundTrip(req *http.Request) (*http.Response, error) {
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	body := string(raw)
	switch {
	case req.URL.Host == "uploads.buffer.com":
		if f.uploadErr != nil {
			return nil, f.uploadErr
		}
		var in struct {
			URL      string
			Metadata struct{ Filename, OrganizationID string }
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, err
		}
		if req.URL.Path != "/uploads/url" || req.Header.Get("Authorization") != "Bearer test-key" || req.Header.Get("Prefer") == "" ||
			in.URL != testGIF || in.Metadata.Filename != "x.gif" || in.Metadata.OrganizationID != "org" {
			return nil, errors.New("unexpected upload request")
		}
		return jsonResponse(f.uploadStatus, f.uploadReply), nil
	case strings.Contains(body, "organizations"):
		return jsonResponse(200, `{"data":{"account":{"organizations":[{"id":"org"}]}}}`), nil
	case strings.Contains(body, "AssetsInput"):
		state := f.assetStates[f.polls]
		f.polls++
		if state == "" {
			return jsonResponse(200, `{"data":{"assets":{"edges":[]}}}`), nil
		}
		return jsonResponse(200, `{"data":{"assets":{"edges":[{"node":{"id":"asset-id","status":"`+state+`"}}]}}}`), nil
	}
	return f.onPost(body), nil
}

func TestPublishPostUploadsMedia(t *testing.T) {
	const processing = `{"id":"asset-id","status":"processing"}`
	tests := []struct {
		name      string
		fake      fakeBuffer
		wantAsset bool
		wantPolls int
	}{
		{"ready at once", fakeBuffer{uploadStatus: 200, uploadReply: `{"id":"asset-id","status":"ready"}`}, true, 0},
		{"ready after polling", fakeBuffer{uploadStatus: 202, uploadReply: processing, assetStates: []string{"processing", "ready"}}, true, 2},
		{"processing fails", fakeBuffer{uploadStatus: 202, uploadReply: processing, assetStates: []string{"failed"}}, false, 1},
		{"never ready", fakeBuffer{uploadStatus: 202, uploadReply: processing, assetStates: []string{"processing", "processing", "processing"}}, false, 3},
		{"asset not found", fakeBuffer{uploadStatus: 202, uploadReply: processing, assetStates: []string{""}}, false, 1},
		{"key lacks the upload permission", fakeBuffer{uploadStatus: 403}, false, 0},
		{"site refuses the download", fakeBuffer{uploadStatus: 422, uploadReply: `{"error":"no"}`}, false, 0},
		{"upload times out", fakeBuffer{uploadErr: context.DeadlineExceeded}, false, 0},
		{"reply without an ID", fakeBuffer{uploadStatus: 200, uploadReply: `{"status":"ready"}`}, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var posts []string
			fake := tt.fake
			fake.onPost = func(body string) *http.Response {
				posts = append(posts, body)
				return jsonResponse(200, `{"data":{"createPost":{"post":{"id":"post-id"}}}}`)
			}
			c := NewClient("test-key")
			c.pollDelay = time.Millisecond
			c.http.Transport = &fake
			// A failed upload must still publish the text, exactly once.
			id, err := c.PublishPost(t.Context(), "channel", "take", testGIF, true, false)
			if err != nil || id != "post-id" || len(posts) != 1 {
				t.Fatalf("PublishPost() = %q, %v, %d posts", id, err, len(posts))
			}
			if got := strings.Contains(posts[0], `"assets":[{"image":{"id":"asset-id"}}]`); got != tt.wantAsset {
				t.Errorf("asset attached = %v, want %v: %s", got, tt.wantAsset, posts[0])
			}
			if strings.Contains(posts[0], testGIF) {
				t.Errorf("post uses the media URL field that Buffer is removing: %s", posts[0])
			}
			if fake.polls != tt.wantPolls {
				t.Errorf("polls = %d, want %d", fake.polls, tt.wantPolls)
			}
		})
	}
}

func TestUploadMediaExplainsMissingPermission(t *testing.T) {
	c := NewClient("test-key")
	c.http.Transport = &fakeBuffer{uploadStatus: 403}
	_, err := c.uploadMedia(t.Context(), testGIF)
	if err == nil {
		t.Fatal("uploadMedia() accepted a key without upload permission")
	}
	for _, want := range []string{"BUFFER_API_KEY", "assets:read", "assets:write"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestPublishPostStopsWhenCancelledDuringUpload(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	posts := 0
	fake := &fakeBuffer{
		uploadStatus: 202, uploadReply: `{"id":"asset-id","status":"processing"}`,
		onPost: func(string) *http.Response { posts++; return jsonResponse(500, "") },
	}
	c := NewClient("test-key")
	c.pollDelay = time.Minute
	c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "uploads.buffer.com" {
			defer cancel()
		}
		return fake.RoundTrip(req)
	})
	_, err := c.PublishPost(ctx, "channel", "take", testGIF, true, false)
	// Nothing was sent, so this must not be recorded as a post.
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrOutcomeUnknown) || posts != 0 {
		t.Fatalf("PublishPost() = %v after %d posts", err, posts)
	}
}
