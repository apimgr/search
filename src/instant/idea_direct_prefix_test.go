package instant

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

var ideaDirectPrefixHeading = regexp.MustCompile(`^##### ([a-z0-9_-]+):`)

func TestIDEADirectAnswerPrefixesAreImplementedOrTracked(t *testing.T) {
	idea, err := os.ReadFile("../../IDEA.md")
	if err != nil {
		t.Fatalf("read IDEA.md direct-answer inventory: %v", err)
	}
	backlog, err := os.ReadFile("../../TODO.AI.md")
	if err != nil {
		t.Fatalf("read TODO.AI.md direct-answer findings: %v", err)
	}
	text := string(idea)
	start := strings.Index(text, "#### Direct Answers (Full Page Results)")
	if start < 0 {
		t.Fatal("IDEA.md direct-answer inventory heading not found")
	}
	section := text[start:]
	if end := strings.Index(section, "#### Direct Answer Behavior"); end >= 0 {
		section = section[:end]
	}
	knownUnimplemented := map[string]bool{
		"cache": true, "directory": true, "mime": true, "license": true,
		"country": true, "slang": true, "rules": true, "word": true,
		"useragent": true,
	}
	registered := NewManager(nil).GetHandlers()
	seen := make(map[string]bool)
	for _, line := range strings.Split(section, "\n") {
		match := ideaDirectPrefixHeading.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		prefix := match[1]
		seen[prefix] = true
		if knownUnimplemented[prefix] {
			if !strings.Contains(string(backlog), "`"+prefix+":`") {
				t.Errorf("unimplemented IDEA prefix %q is not tracked in TODO.AI.md", prefix)
			}
			continue
		}
		if !handlerRecognizesPrefix(registered, prefix) {
			t.Errorf("IDEA direct-answer prefix %q has no registered handler; add it or explicitly track its missing contract", prefix)
		}
	}
	for prefix := range knownUnimplemented {
		if !seen[prefix] {
			t.Errorf("tracked unimplemented prefix %q is not in IDEA.md; remove stale tracking", prefix)
		}
	}
}

func handlerRecognizesPrefix(handlers []Handler, prefix string) bool {
	query := prefix + ":placeholder"
	switch prefix {
	case "asn":
		query = "asn:123"
	case "cve":
		query = "cve:2024-1234"
	case "diff":
		query = "diff:old|||new"
	case "http":
		query = "http:404"
	case "rfc":
		query = "rfc:123"
	case "port":
		query = "port:80"
	case "chmod":
		query = "chmod:755"
	case "beautify":
		query = "beautify:js function() {}"
	case "timestamp":
		query = "timestamp:1700000000"
	case "whois":
		query = "whois:example.com"
	}
	for _, handler := range handlers {
		for _, pattern := range handler.Patterns() {
			if pattern.MatchString(query) {
				return true
			}
		}
	}
	return false
}
