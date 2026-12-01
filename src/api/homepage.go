package api

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/apimgr/search/src/common/i18n"
	"github.com/apimgr/search/src/config"
)

var homepageSectionIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// HomepageResponse is the canonical homepage data rendered at / and returned
// by GET /api/{api_version}/homepage.
type HomepageResponse struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Sections    []HomepageSection `json:"sections"`
}

// HomepageSection is a stable, addressable group of homepage links.
type HomepageSection struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Items       []HomepageItem `json:"items"`
}

// HomepageItem is a link displayed within a homepage section.
type HomepageItem struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

// DefaultHomepage returns the IDEA-backed homepage values, using the exact
// AI.md defaults when IDEA.md does not define homepage content.
func DefaultHomepage() HomepageResponse {
	return HomepageResponse{Title: "search", Description: "", Sections: []HomepageSection{}}
}

// LocalizedHomepage builds the canonical homepage model for both JSON and HTML.
func LocalizedHomepage(manager *i18n.Manager, lang, projectName string) HomepageResponse {
	if manager == nil {
		manager, _ = i18n.CachedDefaultManager()
	}
	if manager == nil {
		return DefaultHomepage()
	}
	if projectName == "" {
		projectName = "search"
	}
	if lang == "" {
		lang = manager.DefaultLanguage()
	}
	return HomepageResponse{
		Title:       manager.Tf(lang, "homepage.title", "project_name", projectName),
		Description: manager.Tf(lang, "homepage.description", "project_name", projectName),
		Sections:    []HomepageSection{},
	}
}

// ValidateHomepage checks the stable IDs and safe link destinations required
// by the homepage data contract.
func ValidateHomepage(homepage HomepageResponse) error {
	if strings.TrimSpace(homepage.Title) == "" {
		return fmt.Errorf("homepage title must not be empty")
	}
	if homepage.Sections == nil {
		return fmt.Errorf("homepage sections must be an array")
	}
	seen := make(map[string]struct{}, len(homepage.Sections))
	for sectionIndex, section := range homepage.Sections {
		if !homepageSectionIDPattern.MatchString(section.ID) {
			return fmt.Errorf("homepage section %d has an invalid ID", sectionIndex)
		}
		if _, ok := seen[section.ID]; ok {
			return fmt.Errorf("homepage section ID %q is duplicated", section.ID)
		}
		seen[section.ID] = struct{}{}
		if section.Items == nil {
			return fmt.Errorf("homepage section %q items must be an array", section.ID)
		}
		itemIDs := make(map[string]struct{}, len(section.Items))
		for itemIndex, item := range section.Items {
			if !homepageSectionIDPattern.MatchString(item.ID) {
				return fmt.Errorf("homepage section %q item %d has an invalid ID", section.ID, itemIndex)
			}
			if _, ok := itemIDs[item.ID]; ok {
				return fmt.Errorf("homepage section %q item ID %q is duplicated", section.ID, item.ID)
			}
			itemIDs[item.ID] = struct{}{}
			if strings.TrimSpace(item.Label) == "" {
				return fmt.Errorf("homepage section %q item %d has an empty label", section.ID, itemIndex)
			}
			if !validHomepageURL(item.URL) {
				return fmt.Errorf("homepage section %q item %d has an invalid URL", section.ID, itemIndex)
			}
		}
	}
	return nil
}

func validHomepageURL(value string) bool {
	if value == "" || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\\\r\n\t") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.User != nil {
		return false
	}
	if strings.HasPrefix(value, "/") {
		return !strings.HasPrefix(value, "//") && parsed.Scheme == "" && parsed.Host == "" && parsed.Path != ""
	}
	return strings.EqualFold(parsed.Scheme, "https") && parsed.Host != "" && parsed.Opaque == ""
}

func (h *Handler) handleHomepage(w http.ResponseWriter, r *http.Request) {
	manager := h.i18nManager
	if manager == nil {
		manager, _ = i18n.CachedDefaultManager()
	}
	lang := "en"
	if manager != nil {
		lang = manager.DetectLanguage(r)
	}
	homepage := LocalizedHomepage(manager, lang, config.InternalName)
	if err := ValidateHomepage(homepage); err != nil {
		h.errorResponse(w, http.StatusInternalServerError, "Internal server error", err.Error(), r)
		return
	}
	h.jsonResponse(w, http.StatusOK, &routeAPIResponse[HomepageResponse]{
		OK:   true,
		Data: homepage,
		Meta: &APIMeta{Version: APIVersion},
	})
}
