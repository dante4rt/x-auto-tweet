package buffer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// errRejected marks a request Buffer refused, so no post was created.
var errRejected = errors.New("rejected by Buffer")

// ErrOutcomeUnknown marks a failed publish that may still have created the post.
var ErrOutcomeUnknown = errors.New("Buffer may have created the post")

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("Buffer returned HTTP %d", int(e)) }

// outcomeUnknown reports whether Buffer may have acted on a request that failed with err.
func outcomeUnknown(err error) bool {
	var status statusError
	if errors.As(err, &status) {
		return status >= http.StatusInternalServerError
	}
	var opErr *net.OpError
	return !(errors.As(err, &opErr) && opErr.Op == "dial")
}

type Client struct {
	key  string
	http *http.Client
}

func NewClient(key string) *Client {
	return &Client{key: key, http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) redact(message string) string {
	return strings.ReplaceAll(message, c.key, "[redacted]")
}

func (c *Client) graphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.buffer.com", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("calling Buffer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp.StatusCode)
	}
	var result struct {
		Data   json.RawMessage
		Errors []struct{ Message string }
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return fmt.Errorf("decoding Buffer response: %w", err)
	}
	if len(result.Errors) != 0 {
		return fmt.Errorf("Buffer request failed: %s", c.redact(result.Errors[0].Message))
	}
	if err := json.Unmarshal(result.Data, out); err != nil {
		return fmt.Errorf("reading Buffer response data: %w", err)
	}
	return nil
}
