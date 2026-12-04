package widget

import (
	"context"
	"testing"
)

func TestRSSFeedURLRejectsUnsafeURLs(t *testing.T) {
	fetcher := NewRSSFetcher(nil)
	for _, rawURL := range []string{
		"file:///etc/passwd",
		"ftp://example.com/feed.xml",
		"http://example.com/feed.xml",
		"http://user:password@example.com/feed.xml",
		"https://user:password@example.com/feed.xml",
		"https://example.com/feed.xml#fragment",
		"//example.com/feed.xml",
		"https://127.0.0.1/feed.xml",
	} {
		t.Run(rawURL, func(t *testing.T) {
			if _, err := fetcher.fetchSingleFeed(context.Background(), rawURL); err == nil {
				t.Fatalf("fetchSingleFeed(%q) unexpectedly succeeded", rawURL)
			}
		})
	}
}
