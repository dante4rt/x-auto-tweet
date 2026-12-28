package klipy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSearchGIFRequestsAtLeastTheMinimumPageSize(t *testing.T) {
	c := NewClient("secret-key")
	c.httpClient.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		if n, _ := strconv.Atoi(req.URL.Query().Get("per_page")); n < 8 {
			t.Errorf("per_page = %d, Klipy requires at least 8", n)
		}
		body := `{"result":true,"data":{"data":[{"id":1,"file":{"md":{"gif":{"url":"https://static.klipy.com/x.gif","size":10}}}}]}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	got, err := c.SearchGIF(t.Context(), "tired dev", 5)
	if err != nil || len(got) != 1 || got[0].URL != "https://static.klipy.com/x.gif" {
		t.Fatalf("SearchGIF() = %+v, %v", got, err)
	}
}

func TestSearchGIFErrorsHideTheKey(t *testing.T) {
	c := NewClient("secret-key")
	c.httpClient.Transport = transportFunc(func(*http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
	_, err := c.SearchGIF(t.Context(), "tired dev", 8)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("SearchGIF() error = %v, want the transport cause", err)
	}
	if strings.Contains(err.Error(), "secret-key") {
		t.Errorf("error leaks the API key: %v", err)
	}
}

func TestSearchGIFStatusErrorsHideTheKey(t *testing.T) {
	c := NewClient("secret-key")
	c.httpClient.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		body := "no route for " + req.URL.Path
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	_, err := c.SearchGIF(t.Context(), "tired dev", 8)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("SearchGIF() error = %v, want status 404", err)
	}
	if strings.Contains(err.Error(), "secret-key") {
		t.Errorf("error leaks the API key: %v", err)
	}
}
