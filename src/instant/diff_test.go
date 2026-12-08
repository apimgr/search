package instant

import (
	"context"
	"strings"
	"testing"
)

func TestDiffHandlerRendersEscapedSideBySideChanges(t *testing.T) {
	handler := NewDiffHandler()
	query := "diff:old <script>|||new & value"
	if !handler.CanHandle(query) {
		t.Fatal("DiffHandler did not recognize its documented trigger")
	}
	answer, err := handler.HandleInstantQuery(context.Background(), query)
	if err != nil {
		t.Fatalf("HandleInstantQuery() error = %v", err)
	}
	if answer == nil || answer.Type != "diff" {
		t.Fatalf("answer = %#v, want diff answer", answer)
	}
	for _, expected := range []string{"instant-diff", "<del>", "<ins>", "&lt;script&gt;", "new &amp; value", "Added: 1; removed: 1"} {
		if !strings.Contains(answer.Content, expected) {
			t.Errorf("diff output missing %q: %s", expected, answer.Content)
		}
	}
	if strings.Contains(answer.Content, "<script>") {
		t.Fatal("diff output rendered input as HTML")
	}
}

func TestDiffHandlerRejectsMalformedTrigger(t *testing.T) {
	handler := NewDiffHandler()
	if handler.CanHandle("diff:missing separator") {
		t.Fatal("DiffHandler accepted a trigger without the triple-pipe separator")
	}
	answer, err := handler.HandleInstantQuery(context.Background(), "diff:missing separator")
	if err != nil || answer != nil {
		t.Fatalf("HandleInstantQuery() = (%#v, %v), want (nil, nil)", answer, err)
	}
}
