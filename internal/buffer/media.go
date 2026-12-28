package buffer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"time"
)

const (
	uploadURL = "https://uploads.buffer.com/uploads/url"
	maxPolls  = 3
)

type asset struct{ ID, Status string }

// uploadMedia has Buffer download mediaURL and returns the asset ID once it is ready.
func (c *Client) uploadMedia(ctx context.Context, mediaURL string) (string, error) {
	orgID, err := c.organizationID(ctx)
	if err != nil {
		return "", err
	}
	media, err := c.startUpload(ctx, orgID, mediaURL)
	if err != nil {
		return "", err
	}
	delay := c.pollDelay
	for poll := 0; media.Status == "processing" && poll < maxPolls; poll++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
		if media, err = c.readAsset(ctx, orgID, media.ID); err != nil {
			return "", err
		}
	}
	if media.ID == "" || media.Status != "ready" {
		return "", fmt.Errorf("Buffer asset %q is not ready, status %q", media.ID, media.Status)
	}
	return media.ID, nil
}

func (c *Client) startUpload(ctx context.Context, orgID, mediaURL string) (asset, error) {
	link, err := url.Parse(mediaURL)
	if err != nil {
		return asset{}, fmt.Errorf("parsing media URL: %w", err)
	}
	body, err := json.Marshal(map[string]any{
		"url":      mediaURL,
		"metadata": map[string]string{"filename": path.Base(link.Path), "organizationId": orgID},
	})
	if err != nil {
		return asset{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, bytes.NewReader(body))
	if err != nil {
		return asset{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	// Stay below the client timeout. A slower download returns 202 and is polled.
	req.Header.Set("Prefer", "wait=10")

	resp, err := c.http.Do(req)
	if err != nil {
		return asset{}, fmt.Errorf("uploading media to Buffer: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusAccepted:
	case http.StatusForbidden:
		return asset{}, errors.New("BUFFER_API_KEY cannot upload media: create a new key with assets:read and assets:write at https://publish.buffer.com/settings/api")
	default:
		return asset{}, fmt.Errorf("uploading media: %w", statusError(resp.StatusCode))
	}
	var media asset
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&media); err != nil {
		return asset{}, fmt.Errorf("decoding Buffer upload response: %w", err)
	}
	return media, nil
}

func (c *Client) readAsset(ctx context.Context, orgID, id string) (asset, error) {
	const query = `query($input: AssetsInput!) { assets(input: $input) { edges { node { id status } } } }`
	var data struct {
		Assets struct{ Edges []struct{ Node asset } }
	}
	vars := map[string]any{"input": map[string]any{"organizationId": orgID, "ids": []string{id}}}
	if err := c.graphQL(ctx, query, vars, &data); err != nil {
		return asset{}, fmt.Errorf("reading Buffer asset: %w", err)
	}
	if len(data.Assets.Edges) != 1 {
		return asset{}, fmt.Errorf("Buffer asset %s not found", id)
	}
	return data.Assets.Edges[0].Node, nil
}
