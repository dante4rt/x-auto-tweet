package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

type story struct {
	ID, Category, URL, Evidence string
	Emoji, Fallback             string
}

var (
	sourceHTTP  = &http.Client{Timeout: 12 * time.Second}
	hnID        = regexp.MustCompile(`^[0-9]+$`)
	poolAddress = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)
	pairName    = regexp.MustCompile(`^[\p{L}\p{N} ._-]{1,30} / [\p{L}\p{N} ._-]{1,15}$`)
)

func queryStories(ctx context.Context, category string, now time.Time) ([]story, error) {
	if category == "meme" {
		return memeStories(ctx, now)
	}
	search := url.Values{
		"query": {category}, "tags": {"story"}, "hitsPerPage": {"10"},
		"numericFilters": {"created_at_i>" + strconv.FormatInt(now.Add(-72*time.Hour).Unix(), 10) + ",points>=10"},
	}
	var result struct {
		Hits []struct {
			ID       string `json:"objectID"`
			Title    string
			Points   int
			Comments int `json:"num_comments"`
		}
	}
	if err := fetchSource(ctx, "https://hn.algolia.com/api/v1/search?"+search.Encode(), &result); err != nil {
		return nil, err
	}
	emoji := "🤖"
	if category == "crypto" {
		emoji = "📊"
	}
	var stories []story
	for _, hit := range result.Hits {
		if !hnID.MatchString(hit.ID) || hit.Title == "" || hit.Comments < 3 {
			continue
		}
		title := html.UnescapeString(hit.Title)
		stories = append(stories, story{
			ID: "hn:" + hit.ID, Category: category, Emoji: emoji,
			URL:      "https://news.ycombinator.com/item?id=" + hit.ID,
			Evidence: fmt.Sprintf("Hacker News discussion headline: %q. Current Hacker News score: %d points and %d comments. Treat the headline as an attributed report.", title, hit.Points, hit.Comments),
			Fallback: fmt.Sprintf("Hacker News readers are discussing “%s”.", title),
		})
	}
	return stories, nil
}

func memeStories(ctx context.Context, now time.Time) ([]story, error) {
	var result struct {
		Data []struct {
			Attributes struct {
				Address   string
				Name      string
				CreatedAt time.Time `json:"pool_created_at"`
			}
			Relationships struct {
				Dex       struct{ Data struct{ ID string } }
				BaseToken struct{ Data struct{ ID string } } `json:"base_token"`
			}
		}
	}
	if err := fetchSource(ctx, "https://api.geckoterminal.com/api/v2/networks/solana/trending_pools?duration=6h", &result); err != nil {
		return nil, err
	}
	var stories []story
	for rank, pool := range result.Data {
		if rank >= 10 {
			break
		}
		a := pool.Attributes
		if a.CreatedAt.Before(now.Add(-72*time.Hour)) || a.CreatedAt.After(now) ||
			!poolAddress.MatchString(a.Address) || !pairName.MatchString(a.Name) {
			continue
		}
		var dex string
		switch pool.Relationships.Dex.Data.ID {
		case "pumpswap":
			dex = "PumpSwap"
		case "pump-fun", "pumpfun", "pump_fun":
			dex = "Pump.fun"
		default:
			continue
		}
		token := pool.Relationships.BaseToken.Data.ID
		if token == "" {
			token = a.Address
		}
		stories = append(stories, story{
			ID: "solana:" + token, Category: "meme", Emoji: "👀",
			URL:      "https://www.geckoterminal.com/solana/pools/" + a.Address,
			Evidence: fmt.Sprintf("GeckoTerminal lists %q at rank %d on its 6-hour Solana trending pools list. The pool trades on %s and was created within the last 72 hours. The rank measures pool attention. It does not show token safety, quality, price direction, or popularity on X.", a.Name, rank+1, dex),
			Fallback: fmt.Sprintf("%s ranks #%d on GeckoTerminal’s 6-hour Solana trending list. It trades on %s.", a.Name, rank+1, dex),
		})
	}
	return stories, nil
}

func fetchSource(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := sourceHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d", req.URL.Host, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
