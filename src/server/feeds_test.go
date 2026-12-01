package server

import (
	"strings"
	"strconv"
	"testing"
	"time"
)

func TestSafeFeedQueryDropsSensitiveQueries(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "phone", query: "+1 (212) 555-0198"},
		{name: "email", query: "name@example.com"},
		{name: "street address", query: "42 Main Street"},
		{name: "po box", query: "PO Box 123"},
		{name: "government number", query: "123456789"},
		{name: "card number", query: "4111111111111111"},
		{name: "social security number", query: "123-45-6789"},
		{name: "ipv4", query: "192.0.2.1"},
		{name: "ipv6", query: "2001:db8::1"},
		{name: "token-like", query: "Abcdefghijklmnopqrst123"},
		{name: "credential URL", query: "https://example.com/?token=abc123"},
		{name: "too long", query: "search " + strings.Repeat("x", 95)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if safeFeedQuery(tt.query) {
				t.Fatalf("safeFeedQuery(%q) = true, want false", tt.query)
			}
		})
	}
}

func TestFeedQueryOrderingUsesPublishedTimeThenStableItemID(t *testing.T) {
	published := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	items := []feedQuery{
		{Query: "zebra", At: published},
		{Query: "older", At: published.Add(-time.Second)},
		{Query: "alpha", At: published},
	}
	if !feedQueryLess(items[2], items[0]) {
		t.Fatal("equal publication times must sort by stable permalink id")
	}
	if !feedQueryLess(items[0], items[1]) {
		t.Fatal("newer publication time must sort first")
	}
}

func TestRecordFeedQueryKeepsNewestBoundedEntries(t *testing.T) {
	server := &Server{}
	base := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	for i := 0; i < 201; i++ {
		server.recordFeedQuery("search "+strconv.Itoa(i), base.Add(time.Duration(i)*time.Second))
	}
	if len(server.feedQueries) != 200 {
		t.Fatalf("recorded queries = %d, want bounded at 200", len(server.feedQueries))
	}
	if got := server.feedQueries[0].Query; got != "search 200" {
		t.Errorf("newest retained query = %q, want %q", got, "search 200")
	}
	if got := server.feedQueries[len(server.feedQueries)-1].Query; got != "search 1" {
		t.Errorf("oldest retained query = %q, want %q", got, "search 1")
	}
}

func TestSafeFeedQueryKeepsOrdinarySearches(t *testing.T) {
	for _, query := range []string{"weather tomorrow", "best hiking trails", "how to bake bread"} {
		if !safeFeedQuery(query) {
			t.Errorf("safeFeedQuery(%q) = false, want true", query)
		}
	}
}
