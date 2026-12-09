package xfeed

import "testing"

const page = `<html><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"timeline":{"entries":[
{"type":"tweet","content":{"tweet":{"id_str":"1","created_at":"Wed Dec 09 13:32:47 +0000 2026","full_text":"JUST IN: news","favorite_count":10,"reply_count":5,"retweet_count":2,"quote_count":1}}},
{"type":"tweet","content":{"tweet":{"id_str":"2","created_at":"Wed Dec 09 13:00:00 +0000 2026","full_text":"a reply","in_reply_to_status_id_str":"9"}}},
{"type":"tweet","content":{"tweet":{"id_str":"3","created_at":"Wed Dec 09 12:00:00 +0000 2026","full_text":"RT","retweeted_status":{"id_str":"8"}}}}
]}}}}</script></html>`

func TestParseKeepsOnlyOriginalPosts(t *testing.T) {
	posts, err := parse([]byte(page), "WatcherGuru")
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0].ID != "1" || posts[0].Replies != 5 || posts[0].CreatedAt.Hour() != 13 {
		t.Fatalf("parse() = %+v", posts)
	}
}

func TestParseFailsLoudlyOnFormatChange(t *testing.T) {
	if _, err := parse([]byte("<html></html>"), "x"); err == nil {
		t.Fatal("parse() accepted a page without embedded data")
	}
}
