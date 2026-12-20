package scheduler

import (
	"testing"
	"time"

	"github.com/dantezy/x-auto-tweet/internal/xfeed"
)

func TestCleanNewsPostRejectsSlop(t *testing.T) {
	slop := []string{
		"two emojis is already too many for a take about leverage traders 💀😭",
		"the 🤡 emoji in the middle of a sentence reads like a bot wrote this post",
		"MIM / SOL ranks #1 on GeckoTerminal's 6-hour Solana trending list. It trades on PumpSwap. 👀",
		"big if true, quantum is coming for your keys and nobody is ready for it",
		"JUST IN: bitcoin hits 49k and the timeline is losing its mind again",
		"quantum computers vs bitcoin — the real question is who migrates first",
		"short",
		"rollups still settle on a multisig and nobody seems to care about it. thoughts?",
	}
	for _, text := range slop {
		if got := cleanNewsPost(text); got != "" {
			t.Errorf("cleanNewsPost(%q) accepted slop", text)
		}
	}
	good := "the scary part isn't the 21 seconds. it's how many old wallets still have exposed pubkeys and nobody's moving them"
	if cleanNewsPost(`"`+good+`"`) != good {
		t.Errorf("cleanNewsPost rejected a human-sounding take")
	}
	withEmoji := "vitalik rediscovering the chargeback is the most tradfi thing i've seen all week 💀"
	if cleanNewsPost(withEmoji) != withEmoji {
		t.Errorf("cleanNewsPost rejected a single trailing emoji")
	}
}

func TestPickPostsPrefersFreshDiscussedSafePosts(t *testing.T) {
	now := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
	posts := []xfeed.Post{
		{ID: "old", Text: "JUST IN: something from yesterday happened", CreatedAt: now.Add(-30 * time.Hour), Replies: 9999},
		{ID: "liked", Text: "JUST IN: $49,000 Bitcoin price update today", CreatedAt: now.Add(-1 * time.Hour), Likes: 4000, Replies: 100},
		{ID: "argued", Text: "JUST IN: quantum estimate on bitcoin private keys", CreatedAt: now.Add(-1 * time.Hour), Likes: 1000, Replies: 600},
		{ID: "tragic", Text: "JUST IN: famous trader died in an accident today", CreatedAt: now.Add(-1 * time.Hour), Replies: 9000},
		{ID: "used", Text: "JUST IN: a post the bot already reacted to", CreatedAt: now.Add(-1 * time.Hour), Replies: 9000},
	}
	got := pickPosts(posts, now, 6*time.Hour, func(id string) bool { return id == "used" })
	if len(got) != 2 || got[0].ID != "argued" || got[1].ID != "liked" {
		t.Fatalf("pickPosts() order = %+v", got)
	}
}

func TestPickRSSFallsBackToOlderNewsOnQuietDays(t *testing.T) {
	now := time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC)
	text := "Some long enough crypto headline for the filter"
	news := []xfeed.Post{
		{ID: "rss:old", Text: text, CreatedAt: now.Add(-31 * time.Hour)},
		{ID: "rss:newer", Text: text, CreatedAt: now.Add(-15 * time.Hour)},
		{ID: "rss:ancient", Text: text, CreatedAt: now.Add(-100 * time.Hour)},
	}
	none := func(string) bool { return false }

	got := pickRSS(news, now, 6*time.Hour, none)
	if len(got) != 2 || got[0].ID != "rss:newer" || got[1].ID != "rss:old" {
		t.Fatalf("quiet day: got %+v, want newer then old, ancient dropped", got)
	}

	fresh := append(news, xfeed.Post{ID: "rss:fresh", Text: text, CreatedAt: now.Add(-1 * time.Hour)})
	if got := pickRSS(fresh, now, 6*time.Hour, none); len(got) != 1 || got[0].ID != "rss:fresh" {
		t.Fatalf("busy day: got %+v, want only the fresh item", got)
	}
}
