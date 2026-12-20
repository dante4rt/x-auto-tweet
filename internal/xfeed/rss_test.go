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

func TestParseRSSAcceptsZoneNameDates(t *testing.T) {
	body := []byte(`<rss><channel><item><title>Defi headline here for the test</title>` +
		`<guid>https://thedefiant.io/a</guid><pubDate>Sun, 20 Dec 2026 01:54:11 GMT</pubDate></item></channel></rss>`)
	posts, err := parseRSS(body, "The Defiant")
	if err != nil || len(posts) != 1 || posts[0].CreatedAt.IsZero() {
		t.Fatalf("parseRSS() = %+v, %v; want one dated post", posts, err)
	}
}
