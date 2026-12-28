package buffer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) organizationID(ctx context.Context) (string, error) {
	var account struct {
		Account struct {
			Organizations []struct{ ID string }
		}
	}
	if err := c.graphQL(ctx, "{ account { organizations { id } } }", nil, &account); err != nil {
		return "", err
	}
	orgs := account.Account.Organizations
	if len(orgs) != 1 {
		return "", fmt.Errorf("expected one Buffer organization, found %d", len(orgs))
	}
	return orgs[0].ID, nil
}

func (c *Client) FindChannel(ctx context.Context, handle string) (string, error) {
	handle = strings.TrimPrefix(strings.TrimSpace(handle), "@")
	orgID, err := c.organizationID(ctx)
	if err != nil {
		return "", err
	}
	var data struct {
		Channels []struct {
			ID, Name, Service, ExternalLink string
			IsDisconnected, IsLocked        bool
		}
	}
	const query = `query($input: ChannelsInput!) {
		channels(input: $input) { id name service externalLink isDisconnected isLocked }
	}`
	vars := map[string]any{"input": map[string]string{"organizationId": orgID}}
	if err := c.graphQL(ctx, query, vars, &data); err != nil {
		return "", err
	}
	var channelID string
	var connected []string
	for _, channel := range data.Channels {
		if !strings.EqualFold(channel.Service, "twitter") && !strings.EqualFold(channel.Service, "x") {
			continue
		}
		connected = append(connected, "@"+strings.TrimPrefix(channel.Name, "@"))
		link, _ := url.Parse(channel.ExternalLink)
		profileMatches := link != nil && strings.EqualFold(strings.Trim(link.Path, "/"), handle)
		if !strings.EqualFold(strings.TrimPrefix(channel.Name, "@"), handle) && !profileMatches {
			continue
		}
		if channel.IsDisconnected || channel.IsLocked {
			return "", fmt.Errorf("reconnect @%s in Buffer before posting", handle)
		}
		if channelID != "" && channelID != channel.ID {
			return "", fmt.Errorf("multiple Buffer channels match @%s", handle)
		}
		channelID = channel.ID
	}
	if channelID == "" && len(connected) > 0 {
		return "", fmt.Errorf("no X channel in Buffer matches @%s, found %s; if the account was renamed, set BUFFER_HANDLE to the new username and recreate the container",
			handle, strings.Join(connected, ", "))
	}
	if channelID == "" {
		return "", fmt.Errorf("connect @%s as an X channel in Buffer", handle)
	}
	return channelID, nil
}

// Publish submits a post for delivery. Buffer publishes it asynchronously.
func (c *Client) Publish(ctx context.Context, channelID, text string, aiAssisted bool) (string, error) {
	return c.PublishPost(ctx, channelID, text, "", aiAssisted, false)
}

// PublishPost is Publish with an optional image or GIF URL and an option to
// save the post as a Buffer draft. If the media fails, it posts the text alone.
func (c *Client) PublishPost(ctx context.Context, channelID, text, mediaURL string, aiAssisted, draft bool) (string, error) {
	assets := []any{}
	if mediaURL != "" {
		assetID, err := c.uploadMedia(ctx, mediaURL)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			slog.Warn("media upload failed, posting text only", "error", err)
		} else {
			assets = append(assets, map[string]any{"image": map[string]string{"id": assetID}})
		}
	}
	input := map[string]any{
		"channelId": channelID, "text": text, "schedulingType": "automatic",
		"mode": "shareNow", "aiAssisted": aiAssisted, "assets": assets, "needsApproval": false,
	}
	if draft {
		input["saveToDraft"] = true
	}
	id, err := c.createPost(ctx, input)
	if len(assets) > 0 && errors.Is(err, errRejected) {
		slog.Warn("Buffer rejected the post with media, posting text only", "error", err)
		input["assets"] = []any{}
		return c.createPost(ctx, input)
	}
	return id, err
}

// PublishQuote quotes an X post, with comment shown above the embedded post.
// A draft waits in Buffer until someone schedules it.
func (c *Client) PublishQuote(ctx context.Context, channelID, tweetID, comment string, aiAssisted, draft bool) (string, error) {
	if tweetID == "" || comment == "" {
		return "", errors.New("a quote post needs a tweet ID and a comment")
	}
	return c.createPost(ctx, map[string]any{
		"channelId": channelID, "schedulingType": "automatic", "mode": "shareNow",
		"aiAssisted": aiAssisted, "assets": []any{}, "needsApproval": false, "saveToDraft": draft,
		"metadata": map[string]any{"twitter": map[string]any{
			"retweet": map[string]string{"id": tweetID, "comment": comment},
		}},
	})
}

func (c *Client) createPost(ctx context.Context, input map[string]any) (string, error) {
	const mutation = `mutation($input: CreatePostInput!) {
		createPost(input: $input) {
			__typename
			... on PostActionSuccess { post { id } }
			... on MutationError { message }
		}
	}`
	var result struct {
		CreatePost struct {
			Typename string `json:"__typename"`
			Message  string
			Post     struct{ ID string }
		}
	}
	if err := c.graphQL(ctx, mutation, map[string]any{"input": input}, &result); err != nil {
		if errors.Is(err, statusError(http.StatusBadRequest)) {
			return "", fmt.Errorf("%w: %w", errRejected, err)
		}
		if outcomeUnknown(err) {
			return "", fmt.Errorf("%w: %w", ErrOutcomeUnknown, err)
		}
		return "", err
	}
	if result.CreatePost.Message != "" {
		message := c.redact(result.CreatePost.Message)
		switch result.CreatePost.Typename {
		case "InvalidInputError":
			return "", fmt.Errorf("%w: %s", errRejected, message)
		case "NotFoundError", "UnauthorizedError", "LimitReachedError":
			return "", fmt.Errorf("Buffer refused the post: %s", message)
		default:
			return "", fmt.Errorf("%w: %s", ErrOutcomeUnknown, message)
		}
	}
	if result.CreatePost.Post.ID == "" {
		return "", fmt.Errorf("%w: no post ID returned", ErrOutcomeUnknown)
	}
	return result.CreatePost.Post.ID, nil
}
