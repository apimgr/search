package bang

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Bang represents a search bang redirect
type Bang struct {
	Shortcut    string   `json:"shortcut" yaml:"shortcut"`
	Name        string   `json:"name" yaml:"name"`
	URL         string   `json:"url,omitempty" yaml:"url,omitempty"`
	Engine      string   `json:"engine,omitempty" yaml:"engine,omitempty"`
	Category    string   `json:"category" yaml:"category"`
	Description string   `json:"description,omitempty" yaml:"description,omitempty"`
	Icon        string   `json:"icon,omitempty" yaml:"icon,omitempty"`
	Aliases     []string `json:"aliases,omitempty" yaml:"aliases,omitempty"`
}

// BangResult represents the result of bang parsing
type BangResult struct {
	Bang      *Bang
	Query     string
	TargetURL string
	// Query was just the bang with no search terms
	IsBangOnly bool
}

// Manager manages bangs from multiple sources
type Manager struct {
	mu       sync.RWMutex
	builtins map[string]*Bang
	custom   map[string]*Bang
	// per-request user bangs from localStorage
	user            map[string]*Bang
	engineAvailable func(string) bool
}

// SetEngineAvailability connects local-engine bangs to the live engine state.
func (m *Manager) SetEngineAvailability(available func(string) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.engineAvailable = available
}

// NewManager creates a new bang manager with built-in defaults
func NewManager() *Manager {
	m := &Manager{
		builtins: make(map[string]*Bang),
		custom:   make(map[string]*Bang),
		user:     make(map[string]*Bang),
	}

	// Load built-in bangs
	for _, b := range defaultBangs {
		m.builtins[b.Shortcut] = b
		for _, alias := range b.Aliases {
			m.builtins[alias] = b
		}
	}

	return m
}

// Builtins returns a stable copy of the built-in shortcut definitions.
func Builtins() []*Bang {
	result := make([]*Bang, 0, len(defaultBangs))
	for _, item := range defaultBangs {
		copy := *item
		copy.Aliases = append([]string(nil), item.Aliases...)
		result = append(result, &copy)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Shortcut < result[j].Shortcut })
	return result
}

// SetCustomBangs sets custom bangs from server configuration
func (m *Manager) SetCustomBangs(bangs []*Bang) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.custom = make(map[string]*Bang)
	for _, b := range bangs {
		m.custom[b.Shortcut] = b
		for _, alias := range b.Aliases {
			m.custom[alias] = b
		}
	}
}

// Parse parses a query for bang commands
// Returns nil if no bang found
func (m *Manager) Parse(query string) *BangResult {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	// Check for bang at start: !g query
	if strings.HasPrefix(query, "!") {
		return m.parseBangPrefix(query)
	}

	// Check for bang at end: query !g
	if idx := strings.LastIndex(query, " !"); idx > 0 {
		return m.parseBangSuffix(query, idx)
	}

	return nil
}

// parseBangPrefix handles "!g query" format
func (m *Manager) parseBangPrefix(query string) *BangResult {
	// Remove leading !
	rest := query[1:]

	// Find the bang shortcut (first word)
	parts := strings.SplitN(rest, " ", 2)
	shortcut := strings.ToLower(parts[0])

	bang := m.lookup(shortcut)
	if bang == nil {
		return nil
	}

	searchQuery := ""
	if len(parts) > 1 {
		searchQuery = strings.TrimSpace(parts[1])
	}

	return &BangResult{
		Bang:       bang,
		Query:      searchQuery,
		TargetURL:  m.buildURL(bang, searchQuery),
		IsBangOnly: searchQuery == "",
	}
}

// parseBangSuffix handles "query !g" format
func (m *Manager) parseBangSuffix(query string, idx int) *BangResult {
	searchQuery := strings.TrimSpace(query[:idx])
	// Skip " !"
	bangPart := query[idx+2:]

	// Get shortcut (may have trailing text)
	parts := strings.SplitN(bangPart, " ", 2)
	shortcut := strings.ToLower(parts[0])

	bang := m.lookup(shortcut)
	if bang == nil {
		return nil
	}

	return &BangResult{
		Bang:       bang,
		Query:      searchQuery,
		TargetURL:  m.buildURL(bang, searchQuery),
		IsBangOnly: searchQuery == "",
	}
}

// lookup finds a bang by shortcut, checking user -> custom -> builtin
func (m *Manager) lookup(shortcut string) *Bang {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Check user bangs first (highest priority)
	if b, ok := m.user[shortcut]; ok {
		if m.isAvailable(b) {
			return b
		}
		return nil
	}

	// Check custom bangs (server config)
	if b, ok := m.custom[shortcut]; ok {
		if m.isAvailable(b) {
			return b
		}
		return nil
	}

	// Check built-in bangs
	if b, ok := m.builtins[shortcut]; ok {
		if m.isAvailable(b) {
			return b
		}
		return nil
	}

	return nil
}

func (m *Manager) isAvailable(b *Bang) bool {
	if b.Engine == "" || m.engineAvailable == nil {
		return true
	}
	return m.engineAvailable(b.Engine)
}

// buildURL builds the target URL with the search query
func (m *Manager) buildURL(bang *Bang, query string) string {
	hasPlaceholder := strings.Contains(bang.URL, "{query}") || strings.Contains(bang.URL, "%s")

	if !hasPlaceholder {
		if query == "" {
			return bang.URL
		}
		// Append query parameter
		if strings.Contains(bang.URL, "?") {
			return bang.URL + "&q=" + url.QueryEscape(query)
		}
		return bang.URL + "?q=" + url.QueryEscape(query)
	}

	escaped := url.QueryEscape(query)
	urlStr := bang.URL
	if strings.Contains(urlStr, "{query}") {
		urlStr = strings.ReplaceAll(urlStr, "{query}", escaped)
	} else {
		// Legacy %s placeholder format
		urlStr = strings.Replace(urlStr, "%s", escaped, 1)
	}

	if query != "" {
		return urlStr
	}

	// Bang-only invocation: the placeholder resolved to an empty value, which
	// can leave a dangling "?q=" / "&text=" query param or an empty trailing
	// path segment. Clean it up via proper URL parsing rather than truncating
	// at the first "?", which used to silently drop every OTHER query
	// parameter for multi-param bang URLs (Google Images' tbm=isch&q=, Google
	// Translate's sl=auto&tl=en&text=, etc.).
	return stripEmptyPlaceholderValue(urlStr)
}

// stripEmptyPlaceholderValue removes empty-valued query parameters left behind
// by substituting an empty search query into a {query}/%s placeholder, and
// trims a trailing path separator left by an emptied path-segment placeholder.
// Other query parameters and path segments are preserved untouched.
func stripEmptyPlaceholderValue(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return strings.TrimSuffix(rawURL, "?")
	}

	if parsed.RawQuery != "" {
		values := parsed.Query()
		for key, vals := range values {
			if len(vals) == 1 && vals[0] == "" {
				values.Del(key)
			}
		}
		parsed.RawQuery = values.Encode()
	}

	parsed.Path = strings.TrimSuffix(parsed.Path, "/")

	return strings.TrimSuffix(parsed.String(), "?")
}

// SetUserBangs sets user-specific bangs (from localStorage)
func (m *Manager) SetUserBangs(bangs []*Bang) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.user = make(map[string]*Bang)
	for _, b := range bangs {
		m.user[b.Shortcut] = b
		for _, alias := range b.Aliases {
			m.user[alias] = b
		}
	}
}

// GetAll returns all available bangs (merged)
func (m *Manager) GetAll() []*Bang {
	m.mu.RLock()
	defer m.mu.RUnlock()

	seen := make(map[string]bool)
	var result []*Bang

	// Add user bangs first
	for _, b := range m.user {
		if !seen[b.Shortcut] && m.isAvailable(b) {
			seen[b.Shortcut] = true
			result = append(result, b)
		}
	}

	// Add custom bangs
	for _, b := range m.custom {
		if !seen[b.Shortcut] && m.isAvailable(b) {
			seen[b.Shortcut] = true
			result = append(result, b)
		}
	}

	// Add built-in bangs
	for _, b := range m.builtins {
		if !seen[b.Shortcut] && m.isAvailable(b) {
			seen[b.Shortcut] = true
			result = append(result, b)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Shortcut < result[j].Shortcut
	})

	return result
}

// GetBuiltins returns built-in bangs only
func (m *Manager) GetBuiltins() []*Bang {
	m.mu.RLock()
	defer m.mu.RUnlock()

	seen := make(map[string]bool)
	var result []*Bang

	for _, b := range m.builtins {
		if !seen[b.Shortcut] && m.isAvailable(b) {
			seen[b.Shortcut] = true
			result = append(result, b)
		}
	}

	return result
}

// GetByCategory returns bangs filtered by category
func (m *Manager) GetByCategory(category string) []*Bang {
	all := m.GetAll()
	var result []*Bang
	for _, b := range all {
		if b.Category == category {
			result = append(result, b)
		}
	}
	return result
}

// GetCategories returns all unique categories
func (m *Manager) GetCategories() []string {
	all := m.GetAll()
	seen := make(map[string]bool)
	var result []string
	for _, b := range all {
		if b.Category != "" && !seen[b.Category] {
			seen[b.Category] = true
			result = append(result, b.Category)
		}
	}
	sort.Strings(result)
	return result
}

// IsBang checks if a query contains a bang
func (m *Manager) IsBang(query string) bool {
	return m.Parse(query) != nil
}

// bangPattern matches bang syntax
var bangPattern = regexp.MustCompile(`(?:^!(\w+)|(\w+)!$|\s!(\w+)(?:\s|$))`)

// ExtractBang extracts just the bang shortcut without full parsing
func ExtractBang(query string) string {
	matches := bangPattern.FindStringSubmatch(query)
	if len(matches) > 1 {
		for _, m := range matches[1:] {
			if m != "" {
				return m
			}
		}
	}
	return ""
}
