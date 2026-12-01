package model

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStripHTML(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "span with class",
			input: `<span class="searchmatch">Google</span>`,
			want:  "Google",
		},
		{
			name:  "multiple spans",
			input: `<span class="searchmatch">Google</span> is a <span class="searchmatch">search</span> engine`,
			want:  "Google is a search engine",
		},
		{
			name:  "HTML entities",
			input: `Tom &amp; Jerry`,
			want:  "Tom & Jerry",
		},
		{
			name:  "mixed tags and entities",
			input: `<b>Bold</b> &amp; <i>italic</i> &lt;text&gt;`,
			want:  "Bold & italic <text>",
		},
		{
			name:  "nested tags",
			input: `<div><span>Nested</span> content</div>`,
			want:  "Nested content",
		},
		{
			name:  "no HTML",
			input: "Plain text without HTML",
			want:  "Plain text without HTML",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "only tags",
			input: "<br><hr>",
			want:  "",
		},
		{
			name:  "common entities",
			input: `&quot;quoted&quot; &apos;text&apos; &nbsp;`,
			want:  "\"quoted\" 'text' \u00A0",
		},
		{
			name:  "self-closing tags",
			input: `Text<br/>more<img src="x"/>end`,
			want:  "Textmoreend",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripHTML(tt.input)
			if got != tt.want {
				t.Errorf("StripHTML(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestResultSanitize(t *testing.T) {
	r := &SearchResult{
		Title:       "  Test Title  ",
		URL:         "  https://example.com  ",
		Content:     "  Description  ",
		Engine:      "  google  ",
		Thumbnail:   "  https://example.com/thumb.jpg  ",
		Author:      "  John Doe  ",
		Domain:      "  example.com  ",
		ImageFormat: "  jpeg  ",
		FileType:    "  pdf  ",
		Language:    "  en  ",
	}

	r.Sanitize()

	if r.Title != "Test Title" {
		t.Errorf("Title = %q, want %q", r.Title, "Test Title")
	}
	if r.URL != "https://example.com" {
		t.Errorf("URL = %q, want %q", r.URL, "https://example.com")
	}
	if r.Content != "Description" {
		t.Errorf("Content = %q, want %q", r.Content, "Description")
	}
	if r.Engine != "google" {
		t.Errorf("Engine = %q, want %q", r.Engine, "google")
	}
	if r.Thumbnail != "https://example.com/thumb.jpg" {
		t.Errorf("Thumbnail = %q, want %q", r.Thumbnail, "https://example.com/thumb.jpg")
	}
	if r.Author != "John Doe" {
		t.Errorf("Author = %q, want %q", r.Author, "John Doe")
	}
	if r.Domain != "example.com" {
		t.Errorf("Domain = %q, want %q", r.Domain, "example.com")
	}
	if r.ImageFormat != "jpeg" {
		t.Errorf("ImageFormat = %q, want %q", r.ImageFormat, "jpeg")
	}
	if r.FileType != "pdf" {
		t.Errorf("FileType = %q, want %q", r.FileType, "pdf")
	}
	if r.Language != "en" {
		t.Errorf("Language = %q, want %q", r.Language, "en")
	}
}

func TestSearchResultsDropNonAbsoluteDestinations(t *testing.T) {
	results := NewSearchResults("query", CategoryGeneral)
	results.AddResults([]SearchResult{
		{Title: "Relative redirect", URL: "/go/v1/encrypted-token", Engine: "fixture"},
		{Title: "Broken absolute redirect", URL: "https://scour.li/go/v1/encrypted-token", Engine: "fixture"},
		{Title: "Protocol-relative", URL: "//example.com/path", Engine: "fixture"},
		{Title: "Unsupported scheme", URL: "javascript:alert(1)", Engine: "fixture"},
		{Title: "Credential-bearing URL", URL: "https://user:password@example.com/path", Engine: "fixture"},
		{Title: "Valid result", URL: "https://example.com/path?utm_source=fixture", Engine: "fixture"},
	})
	results.SanitizeResults()
	if len(results.Results) != 1 {
		t.Fatalf("results = %d, want only the valid absolute destination", len(results.Results))
	}
	if results.Results[0].URL != "https://example.com/path" {
		t.Fatalf("valid result URL = %q, want tracking parameters stripped", results.Results[0].URL)
	}
	if results.TotalResults != 1 {
		t.Fatalf("total results = %d, want 1", results.TotalResults)
	}
}

func TestAddResultDropsNonAbsoluteDestination(t *testing.T) {
	results := NewSearchResults("query", CategoryGeneral)
	results.AddResult(SearchResult{Title: "Broken local link", URL: "/go/v1/encrypted-token"})
	results.SanitizeResults()
	if len(results.Results) != 0 || results.TotalResults != 0 {
		t.Fatalf("relative result was retained: results=%#v total=%d", results.Results, results.TotalResults)
	}
}

func TestResultSanitizeStripsHTML(t *testing.T) {
	r := &SearchResult{
		Title:   `<span class="searchmatch">Google</span> Search`,
		Content: `The <span class="searchmatch">Google</span> search engine &amp; more`,
		URL:     "https://example.com?foo=bar&baz=qux",
	}

	r.Sanitize()

	if r.Title != "Google Search" {
		t.Errorf("Title = %q, want %q", r.Title, "Google Search")
	}
	if r.Content != "The Google search engine & more" {
		t.Errorf("Content = %q, want %q", r.Content, "The Google search engine & more")
	}
	// URL should NOT have HTML entities decoded (preserve URL encoding)
	if r.URL != "https://example.com?foo=bar&baz=qux" {
		t.Errorf("URL = %q, want %q (URL should not be HTML-decoded)", r.URL, "https://example.com?foo=bar&baz=qux")
	}
}

func TestSanitizeURLStripsTrackingParams(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "utm params",
			in:   "https://example.com/article?utm_source=newsletter&utm_medium=email&id=42",
			want: "https://example.com/article?id=42",
		},
		{
			name: "mixed tracking params",
			in:   "https://example.com/?fbclid=test123&gclid=abc123&q=golang",
			want: "https://example.com/?q=golang",
		},
		{
			name: "preserve fragment",
			in:   "https://example.com/path?mc_cid=1&ref=keep#section",
			want: "https://example.com/path?ref=keep#section",
		},
		{
			name: "leave non tracking params",
			in:   "https://example.com/search?q=privacy&lang=en",
			want: "https://example.com/search?q=privacy&lang=en",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SanitizeURL(tt.in); got != tt.want {
				t.Errorf("SanitizeURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResultSanitizeStripsTrackingParams(t *testing.T) {
	r := &SearchResult{
		URL:       "https://example.com/page?utm_source=rss&id=123",
		Thumbnail: "https://cdn.example.com/thumb.jpg?fbclid=test",
	}

	r.Sanitize()

	if r.URL != "https://example.com/page?id=123" {
		t.Errorf("URL = %q, want %q", r.URL, "https://example.com/page?id=123")
	}
	if r.Thumbnail != "https://cdn.example.com/thumb.jpg" {
		t.Errorf("Thumbnail = %q, want %q", r.Thumbnail, "https://cdn.example.com/thumb.jpg")
	}
}

func TestResultExtractDomain(t *testing.T) {
	tests := []struct {
		name   string
		url    string
		domain string
		want   string
	}{
		{"https", "https://example.com/page", "", "example.com"},
		{"http", "http://test.org/path", "", "test.org"},
		{"with www", "https://www.example.com/", "", "example.com"},
		{"subdomain", "https://blog.example.com/post", "", "blog.example.com"},
		{"already set", "https://example.com/page", "preset.com", "preset.com"},
		{"no path", "https://example.com", "", "example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &SearchResult{URL: tt.url, Domain: tt.domain}
			got := r.ExtractDomain()
			if got != tt.want {
				t.Errorf("ExtractDomain() = %q, want %q", got, tt.want)
			}
			// Verify it's also stored
			if r.Domain != tt.want {
				t.Errorf("Domain field = %q, want %q", r.Domain, tt.want)
			}
		})
	}
}

func TestResultAge(t *testing.T) {
	// Test with zero time
	r := &SearchResult{}
	if r.Age() != 0 {
		t.Error("Age() should return 0 for zero PublishedAt")
	}

	// Test with actual time
	r.PublishedAt = time.Now().Add(-2 * time.Hour)
	age := r.Age()
	if age < 2*time.Hour || age > 3*time.Hour {
		t.Errorf("Age() = %v, expected around 2 hours", age)
	}
}

func TestResultIsRecent(t *testing.T) {
	tests := []struct {
		name        string
		publishedAt time.Time
		hours       int
		want        bool
	}{
		{"zero time", time.Time{}, 24, false},
		{"recent", time.Now().Add(-1 * time.Hour), 24, true},
		{"old", time.Now().Add(-48 * time.Hour), 24, false},
		{"exact boundary", time.Now().Add(-23 * time.Hour), 24, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &SearchResult{PublishedAt: tt.publishedAt}
			got := r.IsRecent(tt.hours)
			if got != tt.want {
				t.Errorf("IsRecent(%d) = %v, want %v", tt.hours, got, tt.want)
			}
		})
	}
}

func TestNewSearchResults(t *testing.T) {
	sr := NewSearchResults("test query", CategoryGeneral)

	if sr.Query != "test query" {
		t.Errorf("Query = %q, want %q", sr.Query, "test query")
	}
	if sr.Category != CategoryGeneral {
		t.Errorf("Category = %v, want %v", sr.Category, CategoryGeneral)
	}
	if len(sr.Results) != 0 {
		t.Error("Results should be empty initially")
	}
	if len(sr.Engines) != 0 {
		t.Error("Engines should be empty initially")
	}
	if sr.Page != 1 {
		t.Errorf("Page = %d, want %d", sr.Page, 1)
	}
	if sr.PerPage != 20 {
		t.Errorf("PerPage = %d, want %d", sr.PerPage, 20)
	}
	if sr.SortedBy != SortRelevance {
		t.Errorf("SortedBy = %v, want %v", sr.SortedBy, SortRelevance)
	}
	if sr.Domains == nil {
		t.Error("Domains should not be nil")
	}
	if sr.Languages == nil {
		t.Error("Languages should not be nil")
	}
}

func TestSearchResultsAddResult(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)

	result := SearchResult{
		Title:    "  Test Title  ",
		URL:      "https://example.com/page",
		Content:  "Test content",
		Engine:   "google",
		Language: "en",
	}

	sr.AddResult(result)

	if len(sr.Results) != 1 {
		t.Errorf("Results length = %d, want %d", len(sr.Results), 1)
	}
	if sr.TotalResults != 1 {
		t.Errorf("TotalResults = %d, want %d", sr.TotalResults, 1)
	}
	// Check sanitization happened
	if sr.Results[0].Title != "Test Title" {
		t.Errorf("Result title not sanitized: %q", sr.Results[0].Title)
	}
	// Check facets updated
	if sr.Domains["example.com"] != 1 {
		t.Errorf("Domains[example.com] = %d, want %d", sr.Domains["example.com"], 1)
	}
	if sr.Languages["en"] != 1 {
		t.Errorf("Languages[en] = %d, want %d", sr.Languages["en"], 1)
	}
}

func TestSearchResultsAddResults(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)

	results := []SearchResult{
		{Title: "  Result 1  ", URL: "https://a.com", Language: "en"},
		{Title: "  Result 2  ", URL: "https://b.com", Language: "de"},
		{Title: "  Result 3  ", URL: "https://a.com/page", Language: "en"},
	}

	sr.AddResults(results)

	if len(sr.Results) != 3 {
		t.Errorf("Results length = %d, want %d", len(sr.Results), 3)
	}
	if sr.TotalResults != 3 {
		t.Errorf("TotalResults = %d, want %d", sr.TotalResults, 3)
	}
	// Check sanitization
	if sr.Results[0].Title != "Result 1" {
		t.Errorf("Result 0 title not sanitized: %q", sr.Results[0].Title)
	}
	// Check domain facets
	if sr.Domains["a.com"] != 2 {
		t.Errorf("Domains[a.com] = %d, want %d", sr.Domains["a.com"], 2)
	}
	// Check language facets
	if sr.Languages["en"] != 2 {
		t.Errorf("Languages[en] = %d, want %d", sr.Languages["en"], 2)
	}
	if sr.Languages["de"] != 1 {
		t.Errorf("Languages[de] = %d, want %d", sr.Languages["de"], 1)
	}
}

func TestSearchResultsCalculateTotalPages(t *testing.T) {
	tests := []struct {
		name         string
		totalResults int
		perPage      int
		wantPages    int
	}{
		{"exact fit", 20, 10, 2},
		{"partial page", 25, 10, 3},
		{"single page", 5, 10, 1},
		{"zero results", 0, 10, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sr := &SearchResults{
				TotalResults: tt.totalResults,
				PerPage:      tt.perPage,
			}
			sr.CalculateTotalPages()
			if sr.TotalPages != tt.wantPages {
				t.Errorf("TotalPages = %d, want %d", sr.TotalPages, tt.wantPages)
			}
		})
	}
}

func TestSearchResultsGetPage(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.PerPage = 2

	// Add 5 results
	for i := 1; i <= 5; i++ {
		sr.Results = append(sr.Results, SearchResult{Title: string(rune('A' + i - 1))})
	}

	tests := []struct {
		page       int
		wantCount  int
		wantTitles []string
	}{
		{1, 2, []string{"A", "B"}},
		{2, 2, []string{"C", "D"}},
		{3, 1, []string{"E"}},
		{4, 0, nil},
	}

	for _, tt := range tests {
		results := sr.GetPage(tt.page)
		if len(results) != tt.wantCount {
			t.Errorf("GetPage(%d) returned %d results, want %d", tt.page, len(results), tt.wantCount)
		}
		for i, r := range results {
			if i < len(tt.wantTitles) && r.Title != tt.wantTitles[i] {
				t.Errorf("GetPage(%d)[%d].Title = %q, want %q", tt.page, i, r.Title, tt.wantTitles[i])
			}
		}
	}
}

func TestSearchResultsToJSON(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{Title: "Test", URL: "https://example.com", Engine: "google"})

	var buf bytes.Buffer
	err := sr.ToJSON(&buf, false)
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, `"query":"test"`) {
		t.Error("JSON output should contain query")
	}
	if !strings.Contains(output, `"title":"Test"`) {
		t.Error("JSON output should contain result title")
	}
}

func TestSearchResultsToJSONPretty(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{Title: "Test", URL: "https://example.com", Engine: "google"})

	var buf bytes.Buffer
	err := sr.ToJSON(&buf, true)
	if err != nil {
		t.Fatalf("ToJSON(pretty) error = %v", err)
	}

	output := buf.String()
	// Pretty output should have indentation
	if !strings.Contains(output, "\n  ") {
		t.Error("Pretty JSON should have indentation")
	}
}

func TestSearchResultsToCSV(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:       "Test Result",
		URL:         "https://example.com",
		Content:     "Test content",
		Engine:      "google",
		Category:    CategoryGeneral,
		Author:      "John",
		PublishedAt: time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC),
		Score:       0.95,
	})

	var buf bytes.Buffer
	err := sr.ToCSV(&buf)
	if err != nil {
		t.Fatalf("ToCSV() error = %v", err)
	}

	output := buf.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")

	if len(lines) < 2 {
		t.Fatalf("CSV should have at least 2 lines (header + data), got %d", len(lines))
	}

	// Check header
	if !strings.Contains(lines[0], "Title") {
		t.Error("CSV header should contain Title")
	}
	if !strings.Contains(lines[0], "URL") {
		t.Error("CSV header should contain URL")
	}

	// Check data row
	if !strings.Contains(lines[1], "Test Result") {
		t.Error("CSV data should contain result title")
	}
	if !strings.Contains(lines[1], "https://example.com") {
		t.Error("CSV data should contain URL")
	}
}

func TestSearchResultsToCSVNoPublishedAt(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:  "Test Result",
		URL:    "https://example.com",
		Engine: "google",
	})

	var buf bytes.Buffer
	err := sr.ToCSV(&buf)
	if err != nil {
		t.Fatalf("ToCSV() error = %v", err)
	}

	output := buf.String()
	// Should not error and should have empty published field
	if strings.Count(output, "\n") < 1 {
		t.Error("CSV should have content")
	}
}

func TestSearchResultsToRSS(t *testing.T) {
	sr := NewSearchResults("test query", CategoryGeneral)
	sr.Engines = []string{"google", "bing"}
	sr.AddResult(SearchResult{
		Title:       "Test Result",
		URL:         "https://example.com",
		Content:     "Test description",
		Engine:      "google",
		Author:      "John Doe",
		PublishedAt: time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC),
	})

	var buf bytes.Buffer
	err := sr.ToRSS(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToRSS() error = %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "<?xml") {
		t.Error("RSS should start with XML declaration")
	}
	if !strings.Contains(output, "<rss") {
		t.Error("RSS should contain <rss> element")
	}
	if !strings.Contains(output, `version="2.0"`) {
		t.Error("RSS should have version 2.0")
	}
	if !strings.Contains(output, "Search results for: test query") {
		t.Error("RSS title should contain query")
	}
	if !strings.Contains(output, "<item>") {
		t.Error("RSS should contain items")
	}
	if !strings.Contains(output, "<title>Test Result</title>") {
		t.Error("RSS item should have title")
	}
}

func TestSearchResultsToRSSNoPubDate(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:  "Test",
		URL:    "https://example.com",
		Engine: "google",
	})

	var buf bytes.Buffer
	err := sr.ToRSS(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToRSS() error = %v", err)
	}
}

func TestSearchResultsToAtom(t *testing.T) {
	sr := NewSearchResults("test query", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:       "Test Result",
		URL:         "https://example.com",
		Content:     "Test summary",
		Author:      "John Doe",
		PublishedAt: time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC),
	})

	var buf bytes.Buffer
	err := sr.ToAtom(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToAtom() error = %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "<?xml") {
		t.Error("Atom should start with XML declaration")
	}
	if !strings.Contains(output, "<feed") {
		t.Error("Atom should contain <feed> element")
	}
	if !strings.Contains(output, "http://www.w3.org/2005/Atom") {
		t.Error("Atom should have correct namespace")
	}
	if !strings.Contains(output, "<entry>") {
		t.Error("Atom should contain entries")
	}
	if !strings.Contains(output, "<title>Test Result</title>") {
		t.Error("Atom entry should have title")
	}
	if !strings.Contains(output, "<author>") {
		t.Error("Atom entry should have author")
	}
}

func TestSearchResultsToAtomNoAuthor(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:  "Test",
		URL:    "https://example.com",
		Engine: "google",
	})

	var buf bytes.Buffer
	err := sr.ToAtom(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToAtom() error = %v", err)
	}

	output := buf.String()
	// Should not have author element when author is empty
	if strings.Contains(output, "<author>") {
		t.Error("Atom entry without author should not have <author> element")
	}
}

func TestSearchResultsToAtomNoPubDate(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:  "Test",
		URL:    "https://example.com",
		Engine: "google",
	})

	var buf bytes.Buffer
	err := sr.ToAtom(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToAtom() error = %v", err)
	}
}

func TestResultStruct(t *testing.T) {
	now := time.Now()
	r := SearchResult{
		Title:          "Test Title",
		URL:            "https://example.com/page",
		Content:        "Test content description",
		Engine:         "google",
		Category:       CategoryImages,
		Thumbnail:      "https://example.com/thumb.jpg",
		Author:         "John Doe",
		PublishedAt:    now,
		Domain:         "example.com",
		ImageWidth:     800,
		ImageHeight:    600,
		ImageFormat:    "jpeg",
		Duration:       120,
		ViewCount:      1000,
		FileSize:       1024,
		FileType:       "pdf",
		Score:          0.95,
		Position:       1,
		Relevance:      0.9,
		Popularity:     0.8,
		DuplicateCount: 2,
		Language:       "en",
		Metadata:       map[string]interface{}{"key": "value"},
	}

	if r.Title != "Test Title" {
		t.Errorf("Title = %q, want %q", r.Title, "Test Title")
	}
	if r.ImageWidth != 800 {
		t.Errorf("ImageWidth = %d, want %d", r.ImageWidth, 800)
	}
	if r.Duration != 120 {
		t.Errorf("Duration = %d, want %d", r.Duration, 120)
	}
	if r.Score != 0.95 {
		t.Errorf("Score = %f, want %f", r.Score, 0.95)
	}
}

func TestSearchResultsStruct(t *testing.T) {
	sr := &SearchResults{
		Query:        "test",
		Category:     CategoryNews,
		Results:      []SearchResult{{Title: "Test"}},
		TotalResults: 1,
		Page:         2,
		PerPage:      10,
		TotalPages:   5,
		SearchTime:   0.5,
		Engines:      []string{"google", "bing"},
		Suggestions:  []string{"test 1", "test 2"},
		SortedBy:     SortDate,
		Domains:      map[string]int{"example.com": 1},
		Languages:    map[string]int{"en": 1},
	}

	if sr.Query != "test" {
		t.Errorf("Query = %q, want %q", sr.Query, "test")
	}
	if sr.Page != 2 {
		t.Errorf("Page = %d, want %d", sr.Page, 2)
	}
	if len(sr.Suggestions) != 2 {
		t.Errorf("Suggestions length = %d, want %d", len(sr.Suggestions), 2)
	}
}

func TestResultJSONMarshal(t *testing.T) {
	r := SearchResult{
		Title:    "Test",
		URL:      "https://example.com",
		Content:  "Description",
		Engine:   "google",
		Category: CategoryGeneral,
	}

	data, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("json.Marshal error = %v", err)
	}

	var decoded SearchResult
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}

	if decoded.Title != r.Title {
		t.Errorf("Decoded Title = %q, want %q", decoded.Title, r.Title)
	}
}

func TestRSSStructs(t *testing.T) {
	item := RSSItem{
		Title:       "Test",
		Link:        "https://example.com",
		Description: "Description",
		Author:      "John",
		PubDate:     "Mon, 15 Jan 2024 10:00:00 +0000",
		Source:      "google",
		GUID:        "https://example.com",
	}

	if item.Title != "Test" {
		t.Errorf("RSSItem.Title = %q, want %q", item.Title, "Test")
	}

	channel := RSSChannel{
		Title:         "Test Channel",
		Link:          "https://example.com",
		Description:   "Test",
		Language:      "en",
		LastBuildDate: "Mon, 15 Jan 2024 10:00:00 +0000",
		Items:         []RSSItem{item},
	}

	if channel.Title != "Test Channel" {
		t.Errorf("RSSChannel.Title = %q, want %q", channel.Title, "Test Channel")
	}

	feed := RSSFeed{
		Version: "2.0",
		Channel: channel,
	}

	if feed.Version != "2.0" {
		t.Errorf("RSSFeed.Version = %q, want %q", feed.Version, "2.0")
	}
}

func TestSearchResultsCalculateTotalPagesZeroPerPage(t *testing.T) {
	sr := &SearchResults{
		TotalResults: 100,
		PerPage:      0,
	}
	sr.CalculateTotalPages()
	// When PerPage is 0, division is skipped
	if sr.TotalPages != 0 {
		t.Errorf("TotalPages with zero PerPage = %d, want %d", sr.TotalPages, 0)
	}
}

func TestSearchResultsCalculateTotalPagesNegativePerPage(t *testing.T) {
	sr := &SearchResults{
		TotalResults: 100,
		PerPage:      -5,
	}
	sr.CalculateTotalPages()
	// When PerPage is negative, division is skipped
	if sr.TotalPages != 0 {
		t.Errorf("TotalPages with negative PerPage = %d, want %d", sr.TotalPages, 0)
	}
}

func TestSearchResultsUpdateFacetsEmptyDomain(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)

	// Add a result with empty URL which will result in empty domain
	result := SearchResult{
		Title:    "Test",
		URL:      "",
		Language: "en",
	}

	sr.AddResult(result)

	// Domains should not have empty string key
	if _, exists := sr.Domains[""]; exists {
		t.Error("Empty domain should not be added to Domains map")
	}
	// But language should still be added
	if sr.Languages["en"] != 1 {
		t.Errorf("Languages[en] = %d, want %d", sr.Languages["en"], 1)
	}
}

func TestSearchResultsUpdateFacetsEmptyLanguage(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)

	// Add a result with no language
	result := SearchResult{
		Title:    "Test",
		URL:      "https://example.com",
		Language: "",
	}

	sr.AddResult(result)

	// Domain should be added
	if sr.Domains["example.com"] != 1 {
		t.Errorf("Domains[example.com] = %d, want %d", sr.Domains["example.com"], 1)
	}
	// Empty language should not be added
	if _, exists := sr.Languages[""]; exists {
		t.Error("Empty language should not be added to Languages map")
	}
}

func TestSearchResultsAddResultsEmpty(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResults([]SearchResult{})

	if len(sr.Results) != 0 {
		t.Errorf("Results length = %d, want %d", len(sr.Results), 0)
	}
	if sr.TotalResults != 0 {
		t.Errorf("TotalResults = %d, want %d", sr.TotalResults, 0)
	}
}

func TestResultExtractDomainEmptyURL(t *testing.T) {
	r := &SearchResult{URL: ""}
	domain := r.ExtractDomain()
	if domain != "" {
		t.Errorf("ExtractDomain() = %q for empty URL, want empty string", domain)
	}
}

func TestResultExtractDomainNoProtocol(t *testing.T) {
	r := &SearchResult{URL: "example.com/path"}
	domain := r.ExtractDomain()
	if domain != "example.com" {
		t.Errorf("ExtractDomain() = %q, want %q", domain, "example.com")
	}
}

func TestResultExtractDomainWWWOnly(t *testing.T) {
	r := &SearchResult{URL: "www.example.com"}
	domain := r.ExtractDomain()
	if domain != "example.com" {
		t.Errorf("ExtractDomain() = %q, want %q", domain, "example.com")
	}
}

func TestSearchResultsGetPageStartAtEnd(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.PerPage = 10

	// Add exactly 10 results
	for i := 0; i < 10; i++ {
		sr.Results = append(sr.Results, SearchResult{Title: string(rune('A' + i))})
	}

	// Page 2 should return empty since we only have 10 results
	results := sr.GetPage(2)
	if len(results) != 0 {
		t.Errorf("GetPage(2) returned %d results, want 0", len(results))
	}
}

func TestSearchResultsGetPageFirstPage(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.PerPage = 5

	for i := 0; i < 12; i++ {
		sr.Results = append(sr.Results, SearchResult{Title: string(rune('A' + i))})
	}

	results := sr.GetPage(1)
	if len(results) != 5 {
		t.Errorf("GetPage(1) returned %d results, want 5", len(results))
	}
	if results[0].Title != "A" {
		t.Errorf("First result title = %q, want %q", results[0].Title, "A")
	}
}

func TestSearchResultsMultipleAddResult(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)

	sr.AddResult(SearchResult{Title: "First", URL: "https://a.com", Language: "en"})
	sr.AddResult(SearchResult{Title: "Second", URL: "https://a.com/page", Language: "en"})
	sr.AddResult(SearchResult{Title: "Third", URL: "https://b.com", Language: "de"})

	if len(sr.Results) != 3 {
		t.Errorf("Results length = %d, want %d", len(sr.Results), 3)
	}
	if sr.Domains["a.com"] != 2 {
		t.Errorf("Domains[a.com] = %d, want %d", sr.Domains["a.com"], 2)
	}
	if sr.Languages["en"] != 2 {
		t.Errorf("Languages[en] = %d, want %d", sr.Languages["en"], 2)
	}
}

func TestResultSanitizeEmptyFields(t *testing.T) {
	r := &SearchResult{
		Title:       "",
		URL:         "",
		Content:     "",
		Engine:      "",
		Thumbnail:   "",
		Author:      "",
		Domain:      "",
		ImageFormat: "",
		FileType:    "",
		Language:    "",
	}

	r.Sanitize()

	// All fields should remain empty after sanitize
	if r.Title != "" || r.URL != "" || r.Content != "" || r.Engine != "" {
		t.Error("Empty fields should remain empty after Sanitize")
	}
}

func TestResultIsRecentEdgeCase(t *testing.T) {
	// Test exactly at boundary
	r := &SearchResult{PublishedAt: time.Now().Add(-24 * time.Hour)}

	// Should NOT be recent when checking for 24 hours (equal time)
	if r.IsRecent(24) {
		t.Error("Result exactly 24 hours old should not be recent for 24 hour check")
	}

	// Should be recent when checking for 25 hours
	if !r.IsRecent(25) {
		t.Error("Result 24 hours old should be recent for 25 hour check")
	}
}

func TestResultAgeFuture(t *testing.T) {
	// Test with future date
	r := &SearchResult{PublishedAt: time.Now().Add(1 * time.Hour)}
	age := r.Age()
	if age >= 0 {
		t.Errorf("Age() for future date should be negative, got %v", age)
	}
}

func TestSearchResultsToJSONEncoding(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:    "Test [Title] & \"Special\"",
		URL:      "https://example.com?foo=bar&baz=qux",
		Content:  "Content with special chars: []&\"'",
		Engine:   "google",
		Category: CategoryGeneral,
	})

	var buf bytes.Buffer
	err := sr.ToJSON(&buf, false)
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}

	// Verify it's valid JSON by parsing it back
	var decoded SearchResults
	err = json.Unmarshal(buf.Bytes(), &decoded)
	if err != nil {
		t.Fatalf("json.Unmarshal error = %v", err)
	}

	// Note: HTML-like tags are stripped by Sanitize(), so we use brackets instead
	if decoded.Results[0].Title != "Test [Title] & \"Special\"" {
		t.Errorf("Title not properly encoded/decoded: %q", decoded.Results[0].Title)
	}
}

func TestSearchResultsToCSVMultipleRows(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.AddResult(SearchResult{
		Title:   "Result 1",
		URL:     "https://a.com",
		Content: "Content 1",
		Engine:  "google",
	})
	sr.AddResult(SearchResult{
		Title:   "Result 2",
		URL:     "https://b.com",
		Content: "Content 2",
		Engine:  "bing",
	})

	var buf bytes.Buffer
	err := sr.ToCSV(&buf)
	if err != nil {
		t.Fatalf("ToCSV() error = %v", err)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	// 1 header + 2 data rows
	if len(lines) != 3 {
		t.Errorf("CSV should have 3 lines, got %d", len(lines))
	}
}

func TestSearchResultsToRSSMultipleItems(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)
	sr.Engines = []string{"google"}

	for i := 0; i < 3; i++ {
		sr.AddResult(SearchResult{
			Title:  string(rune('A' + i)),
			URL:    "https://example.com/" + string(rune('a'+i)),
			Engine: "google",
		})
	}

	var buf bytes.Buffer
	err := sr.ToRSS(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToRSS() error = %v", err)
	}

	output := buf.String()
	// Count item tags
	itemCount := strings.Count(output, "<item>")
	if itemCount != 3 {
		t.Errorf("RSS should have 3 items, got %d", itemCount)
	}
}

func TestSearchResultsToAtomMultipleEntries(t *testing.T) {
	sr := NewSearchResults("test", CategoryGeneral)

	for i := 0; i < 3; i++ {
		sr.AddResult(SearchResult{
			Title:  string(rune('A' + i)),
			URL:    "https://example.com/" + string(rune('a'+i)),
			Engine: "google",
		})
	}

	var buf bytes.Buffer
	err := sr.ToAtom(&buf, "https://search.example.com")
	if err != nil {
		t.Fatalf("ToAtom() error = %v", err)
	}

	output := buf.String()
	// Count entry tags
	entryCount := strings.Count(output, "<entry>")
	if entryCount != 3 {
		t.Errorf("Atom should have 3 entries, got %d", entryCount)
	}
}

func TestSortOrderConstants(t *testing.T) {
	tests := []struct {
		order SortOrder
		want  string
	}{
		{SortRelevance, "relevance"},
		{SortDate, "date"},
		{SortDateAsc, "date_asc"},
		{SortPopularity, "popularity"},
		{SortRandom, "random"},
	}

	for _, tt := range tests {
		if string(tt.order) != tt.want {
			t.Errorf("SortOrder %v = %q, want %q", tt.order, string(tt.order), tt.want)
		}
	}
}
