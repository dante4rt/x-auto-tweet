package xfeed

import (
	"os"
	"strings"
	"testing"
)

func TestParseRSSReadsCointelegraph(t *testing.T) {
	body, err := os.ReadFile("testdata/cointelegraph.xml")
	if err != nil {
		t.Fatal(err)
	}
	posts, err := parseRSS(body, "Cointelegraph")
	if err != nil || len(posts) == 0 {
		t.Fatalf("parseRSS() = %d posts, %v", len(posts), err)
	}
	p := posts[0]
	if !strings.HasPrefix(p.ID, "rss:https://cointelegraph.com/") || p.CreatedAt.IsZero() ||
		!strings.HasPrefix(p.Text, "Blockchain.com among first") || strings.Contains(p.Text, "<p") {
		t.Fatalf("first post = %+v", p)
	}
}
