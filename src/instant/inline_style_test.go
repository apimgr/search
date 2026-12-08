package instant

import (
	"context"
	"strings"
	"testing"
)

func TestInstantAnswerMarkupUsesStylesheetClasses(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name    string
		handler Handler
		query   string
		class   string
	}{
		{"ascii", NewASCIIHandler(), "ascii: HELLO", "ascii-art"},
		{"emoji", NewEmojiHandler(), "emoji: smile", "emoji-grid"},
		{"entity", NewHTMLEntityHandler(), "encode html: <", "entity-table"},
		{"http status", NewHTTPCodeHandler(), "http: 404", "http-code-status"},
		{"unicode", NewUnicodeHandler(), "unicode: A", "char-display"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			answer, err := test.handler.HandleInstantQuery(ctx, test.query)
			if err != nil {
				t.Fatalf("HandleInstantQuery() error = %v", err)
			}
			if answer == nil {
				t.Fatal("HandleInstantQuery() returned nil")
			}
			if strings.Contains(answer.Content, `style=`) {
				t.Fatalf("answer contains inline style: %s", answer.Content)
			}
			if !strings.Contains(answer.Content, test.class) {
				t.Errorf("answer does not contain stylesheet class %q", test.class)
			}
		})
	}
}
