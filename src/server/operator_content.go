package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	stdhtml "html"
	"html/template"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/apimgr/search/src/cache"
	"github.com/apimgr/search/src/common/version"
	"github.com/apimgr/search/src/config"
	xhtml "golang.org/x/net/html"
)

const maxOperatorContentBytes = 256 << 10

type operatorContentCacheEntry struct {
	found   bool
	content template.HTML
}

var operatorContentCache = struct {
	sync.RWMutex
	entries map[string]operatorContentCacheEntry
}{entries: make(map[string]operatorContentCacheEntry)}

var operatorContentPreviewLog = struct {
	sync.Mutex
	seen map[string]struct{}
}{seen: make(map[string]struct{})}

func resetOperatorContentPreviewLog() {
	operatorContentPreviewLog.Lock()
	operatorContentPreviewLog.seen = make(map[string]struct{})
	operatorContentPreviewLog.Unlock()
}

func operatorHTMLExists(name, lang string, page PageData) bool {
	if name != "header" && name != "about" && name != "privacy" && name != "terms" && name != "footer" {
		return false
	}
	if _, ok := configuredOperatorContent(name, lang, page); ok {
		return true
	}
	root := filepath.Join(config.GetConfigDir(), "html")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return false
	}
	extensions := []string{".html", ".md", ".txt"}
	if name == "header" || name == "footer" {
		extensions = []string{".html"}
	}
	for _, extension := range extensions {
		candidates := []string{}
		if lang != "" {
			candidates = append(candidates, filepath.Join(root, name+"."+lang+extension))
		}
		candidates = append(candidates, filepath.Join(root, name+extension))
		for _, path := range candidates {
			if _, err := readOperatorContent(root, path); err == nil {
				return true
			} else if !os.IsNotExist(err) {
				if cached, ok := cachedOperatorContent(root, name, lang); ok && cached.found {
					return true
				}
			}
		}
	}
	return false
}

func loadOperatorHTML(name, lang string, page PageData) template.HTML {
	if name != "header" && name != "about" && name != "privacy" && name != "terms" && name != "footer" {
		return ""
	}
	if entry, ok := configuredOperatorContent(name, lang, page); ok {
		rawContents := entry.body
		contents := expandOperatorVariables(entry.body, page)
		switch entry.format {
		case "md":
			contents = string(markdownToHTML(contents))
		case "txt":
			contents = operatorTextHTML(contents)
		}
		result := sanitizeOperatorHTMLWithHeadingFloor(contents, name == "header" || name == "footer", operatorContentHeadingFloor(name))
		logOperatorContentPreview(name, rawContents, contents, string(result))
		return result
	}
	root := filepath.Join(config.GetConfigDir(), "html")
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return ""
	}
	extensions := []string{".html", ".md", ".txt"}
	if name == "header" || name == "footer" {
		extensions = []string{".html"}
	}
	for _, extension := range extensions {
		candidates := []string{}
		if lang != "" {
			candidates = append(candidates, filepath.Join(root, name+"."+lang+extension))
		}
		candidates = append(candidates, filepath.Join(root, name+extension))
		invalidFile := false
		for _, path := range candidates {
			contents, err := readOperatorContent(root, path)
			if err != nil {
				if !os.IsNotExist(err) {
					invalidFile = true
					slog.Warn("operator content file ignored", "file", filepath.Base(path), "error", err)
				}
				continue
			}
			rawContents := contents
			contents = expandOperatorVariables(contents, page)
			switch extension {
			case ".md":
				contents = string(markdownToHTML(contents))
			case ".txt":
				contents = operatorTextHTML(contents)
			}
			result := sanitizeOperatorHTMLWithHeadingFloor(contents, name == "header" || name == "footer", operatorContentHeadingFloor(name))
			logOperatorContentPreview(name, rawContents, contents, string(result))
			cacheOperatorContent(root, name, lang, operatorContentCacheEntry{found: true, content: result})
			return result
		}
		if invalidFile {
			if cached, ok := cachedOperatorContent(root, name, lang); ok && cached.found {
				return cached.content
			}
		}
	}
	return ""
}

func logOperatorContentPreview(name, raw, processed, sanitized string) {
	if name != "footer" {
		return
	}
	digest := sha256.Sum256([]byte(raw))
	key := name + ":" + hex.EncodeToString(digest[:])
	operatorContentPreviewLog.Lock()
	if _, ok := operatorContentPreviewLog.seen[key]; ok {
		operatorContentPreviewLog.Unlock()
		return
	}
	operatorContentPreviewLog.seen[key] = struct{}{}
	operatorContentPreviewLog.Unlock()
	slog.Info("operator footer sanitization preview", "raw_input", raw, "sanitized_output", sanitized)
	if processed != sanitized {
		slog.Warn("server.branding.content.footer was sanitized", "key", "server.branding.content.footer")
	}
}

type resolvedOperatorContent struct {
	format string
	body   string
}

func configuredOperatorContent(name, lang string, page PageData) (resolvedOperatorContent, bool) {
	if page.Config == nil {
		return resolvedOperatorContent{}, false
	}
	entry, ok := page.Config.Server.Branding.Content[name]
	if !ok {
		return resolvedOperatorContent{}, false
	}
	format := strings.ToLower(strings.TrimSpace(entry.Format))
	if format == "" {
		format = "md"
		if name == "header" || name == "footer" {
			format = "html"
		}
	}
	if name == "header" || name == "footer" {
		if format != "html" {
			slog.Warn("operator content ignored", "key", "server.branding.content."+name, "reason", "header and footer require html format")
			return resolvedOperatorContent{}, false
		}
	} else if format != "md" && format != "html" && format != "txt" {
		slog.Warn("operator content ignored", "key", "server.branding.content."+name, "reason", "unsupported format")
		return resolvedOperatorContent{}, false
	}
	body := resolveOperatorBody(entry.Body, lang)
	if len(body) > maxOperatorContentBytes {
		slog.Warn("operator content ignored", "key", "server.branding.content."+name, "reason", "body exceeds 256 KiB")
		return resolvedOperatorContent{}, false
	}
	if strings.TrimSpace(body) == "" {
		return resolvedOperatorContent{}, false
	}
	return resolvedOperatorContent{format: format, body: body}, true
}

func resolveOperatorBody(body any, lang string) string {
	switch value := body.(type) {
	case string:
		return value
	case map[string]any:
		if localized, ok := value[lang].(string); ok && strings.TrimSpace(localized) != "" {
			return localized
		}
		if fallback, ok := value["default"].(string); ok {
			return fallback
		}
	case map[any]any:
		if localized, ok := value[lang].(string); ok && strings.TrimSpace(localized) != "" {
			return localized
		}
		if fallback, ok := value["default"].(string); ok {
			return fallback
		}
	}
	return ""
}

func operatorContentCacheKey(root, name, lang string) string {
	return cache.Key("server:operator-content", root, name, lang)
}

func cachedOperatorContent(root, name, lang string) (operatorContentCacheEntry, bool) {
	operatorContentCache.RLock()
	defer operatorContentCache.RUnlock()
	entry, ok := operatorContentCache.entries[operatorContentCacheKey(root, name, lang)]
	return entry, ok
}

func cacheOperatorContent(root, name, lang string, entry operatorContentCacheEntry) {
	operatorContentCache.Lock()
	defer operatorContentCache.Unlock()
	operatorContentCache.entries[operatorContentCacheKey(root, name, lang)] = entry
}

func readOperatorContent(root, path string) (string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("symlink target escapes html directory")
	}
	info, err := os.Stat(resolvedPath)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > maxOperatorContentBytes {
		return "", fmt.Errorf("file must be a private regular file no larger than 256 KiB")
	}
	data, err := os.ReadFile(resolvedPath)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func operatorTextHTML(contents string) string {
	paragraphs := strings.Split(strings.TrimSpace(contents), "\n\n")
	var output strings.Builder
	for _, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		output.WriteString("<p>")
		output.WriteString(strings.ReplaceAll(stdhtml.EscapeString(paragraph), "\n", "<br>"))
		output.WriteString("</p>")
	}
	return output.String()
}

func operatorContentHeadingFloor(name string) int {
	if name == "about" || name == "privacy" || name == "terms" {
		return 3
	}
	return 0
}

func sanitizeOperatorHTML(source string, strict bool) template.HTML {
	return sanitizeOperatorHTMLWithHeadingFloor(source, strict, 0)
}

func sanitizeOperatorHTMLWithHeadingFloor(source string, strict bool, headingFloor int) template.HTML {
	document, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return template.HTML(stdhtml.EscapeString(source))
	}
	if headingFloor > 0 {
		relevelOperatorHeadings(document, headingFloor)
	}
	var output strings.Builder
	var render func(*xhtml.Node)
	render = func(node *xhtml.Node) {
		switch node.Type {
		case xhtml.TextNode:
			output.WriteString(stdhtml.EscapeString(node.Data))
		case xhtml.ElementNode:
			if node.Data == "script" || node.Data == "style" || node.Data == "iframe" || node.Data == "object" || node.Data == "svg" || node.Data == "math" || node.Data == "form" || node.Data == "input" || node.Data == "button" || node.Data == "textarea" || node.Data == "select" {
				return
			}
			outputElement := node.Data
			if len(outputElement) == 2 && outputElement[0] == 'h' && outputElement[1] >= '1' && outputElement[1] <= '6' && int(outputElement[1]-'0') < headingFloor {
				outputElement = "h" + strconv.Itoa(headingFloor)
			}
			if operatorAllowedElement(node.Data, strict) {
				output.WriteByte('<')
				output.WriteString(outputElement)
				for _, attribute := range node.Attr {
					value, keep := operatorAllowedAttribute(node.Data, attribute.Key, attribute.Val, strict)
					if keep {
						fmt.Fprintf(&output, " %s=\"%s\"", attribute.Key, stdhtml.EscapeString(value))
					}
				}
				if node.Data == "a" {
					output.WriteString(` rel="noopener noreferrer nofollow ugc"`)
				}
				output.WriteByte('>')
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				render(child)
			}
			if operatorAllowedElement(node.Data, strict) && node.Data != "br" && node.Data != "hr" && node.Data != "img" {
				output.WriteString("</" + outputElement + ">")
			}
		case xhtml.DocumentNode:
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				render(child)
			}
		}
	}
	render(document)
	return template.HTML(output.String())
}

func relevelOperatorHeadings(root *xhtml.Node, floor int) {
	minimum := 7
	var headings []*xhtml.Node
	var collect func(*xhtml.Node)
	collect = func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && len(node.Data) == 2 && node.Data[0] == 'h' && node.Data[1] >= '1' && node.Data[1] <= '6' {
			level := int(node.Data[1] - '0')
			if level < minimum {
				minimum = level
			}
			headings = append(headings, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			collect(child)
		}
	}
	collect(root)
	if len(headings) == 0 {
		return
	}
	previous := floor - 1
	for _, heading := range headings {
		level := int(heading.Data[1] - '0')
		releveled := floor + level - minimum
		if releveled > previous+1 {
			releveled = previous + 1
		}
		if releveled > 6 {
			releveled = 6
		}
		heading.Data = "h" + strconv.Itoa(releveled)
		previous = releveled
	}
}

func operatorAllowedElement(name string, strict bool) bool {
	allowed := map[string]bool{
		"a": true, "blockquote": true, "br": true, "code": true, "del": true,
		"em": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
		"hr": true, "li": true, "ol": true, "p": true, "pre": true, "strong": true,
		"table": true, "tbody": true, "td": true, "th": true, "thead": true, "tr": true,
		"ul": true, "div": true, "span": true, "img": true, "b": true, "i": true,
		"u": true, "s": true, "small": true, "dl": true, "dt": true, "dd": true, "sup": true, "sub": true,
	}
	if strict {
		return map[string]bool{
			"p": true, "br": true, "span": true, "div": true, "strong": true, "b": true,
			"em": true, "i": true, "u": true, "s": true, "small": true,
			"h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
			"ul": true, "ol": true, "li": true, "a": true, "img": true,
		}[name]
	}
	return allowed[name]
}

func operatorAllowedAttribute(element, name, value string, strict bool) (string, bool) {
	switch name {
	case "class", "id":
		return value, true
	case "title":
		return value, element == "a" || element == "img"
	case "target":
		return value, element == "a" && (value == "_blank" || value == "_self")
	case "rel":
		return value, false
	case "alt", "width", "height":
		return value, element == "img"
	case "src":
		return value, element == "img" && safeOperatorImageURL(value, strict)
	case "href":
		if element != "a" || !safeOperatorLinkURL(value, strict) || strings.Contains(strings.ToLower(value), "/server/contact") {
			return "", false
		}
		return value, true
	default:
		return "", false
	}
}

func safeOperatorLinkURL(value string, strict bool) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.User != nil || strings.EqualFold(parsed.Scheme, "javascript") || strings.EqualFold(parsed.Scheme, "data") {
		return false
	}
	if strict {
		return strings.EqualFold(parsed.Scheme, "https") || parsed.Scheme == "" && !strings.HasPrefix(value, "//") || strings.HasPrefix(value, "#")
	}
	return strings.EqualFold(parsed.Scheme, "https") || strings.EqualFold(parsed.Scheme, "http") || parsed.Scheme == "" && !strings.HasPrefix(value, "//") || strings.HasPrefix(value, "#")
}

func safeOperatorImageURL(value string, strict bool) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.User != nil {
		return false
	}
	if strict {
		return strings.EqualFold(parsed.Scheme, "https") || parsed.Scheme == "" && !strings.HasPrefix(value, "//")
	}
	return strings.EqualFold(parsed.Scheme, "https") || strings.EqualFold(parsed.Scheme, "data") || parsed.Scheme == "" && !strings.HasPrefix(value, "//")
}

func expandOperatorVariables(contents string, page PageData) string {
	values := map[string]string{
		"{current_year}":    fmt.Sprint(time.Now().Year()),
		"{project_name}":    "search",
		"{project_org}":     "apimgr",
		"{project_version}": version.Version,
		"{build_datetime}":  page.BuildDate,
		"{onion_address}":   page.OnionAddress,
		"{i2p_address}":     page.I2PAddress,
	}
	for variable, value := range values {
		contents = strings.ReplaceAll(contents, variable, value)
	}
	return contents
}
