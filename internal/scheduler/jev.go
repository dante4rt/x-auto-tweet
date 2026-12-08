package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var jevHTTP = &http.Client{Timeout: 15 * time.Second}

type qualityScores struct {
	Grounded, Clear float64
}

func judgePost(ctx context.Context, key, evidence, text string) (qualityScores, error) {
	body, err := json.Marshal(map[string]any{
		"model": "jev-latest",
		"state": map[string]string{"evidence": evidence, "post": text},
		"questions": map[string]any{
			"grounded": map[string]string{
				"type":         "noul",
				"instructions": "Does the post state only facts in the evidence? A headline may be reported as a discussion or attributed claim. A pool rank must keep its stated source, time window, and scope.",
			},
			"clear": map[string]any{
				"type":         "noul",
				"instructions": "Can the reader understand the point on the first read? Ignore a single emoji at the end. Exchange names, token symbols, and market pair names are normal here.",
				"criteria": map[string]string{
					"true":  "One specific observation in plain English. Neutral factual wording or a dry aside both qualify.",
					"false": "The point is hard to understand, vague, or buried. The post uses hype, engagement bait, financial advice, or insults.",
				},
			},
		},
	})
	if err != nil {
		return qualityScores{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.typesafe.ai/v1/systemone", bytes.NewReader(body))
	if err != nil {
		return qualityScores{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := jevHTTP.Do(req)
	if err != nil {
		return qualityScores{}, fmt.Errorf("calling Jev: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return qualityScores{}, fmt.Errorf("Jev returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Answers map[string]struct {
			Type string
			Noul *float64
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return qualityScores{}, fmt.Errorf("decoding Jev response: %w", err)
	}
	grounded, clear := result.Answers["grounded"], result.Answers["clear"]
	if grounded.Type != "noul" || clear.Type != "noul" || grounded.Noul == nil || clear.Noul == nil ||
		*grounded.Noul < 0 || *grounded.Noul > 1 || *clear.Noul < 0 || *clear.Noul > 1 {
		return qualityScores{}, errors.New("Jev did not return valid grounding and clarity scores")
	}
	return qualityScores{Grounded: *grounded.Noul, Clear: *clear.Noul}, nil
}
