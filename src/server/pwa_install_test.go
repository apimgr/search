package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
)

func TestPWAInstallControlsRenderInMainBodySection(t *testing.T) {
	server := newTestServer(t)
	request := newHTMLPageRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	server.setupRoutes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", response.Code, http.StatusOK)
	}
	body := response.Body.String()
	mainStart := strings.Index(body, "<main ")
	mainEnd := strings.Index(body, "</main>")
	section := strings.Index(body, `data-pwa-install-section`)
	button := strings.Index(body, `data-pwa-install hidden`)
	dialog := strings.Index(body, `id="pwa-install-dialog"`)
	footer := strings.Index(body, "<footer")
	sectionEnd := -1
	if section >= 0 {
		if offset := strings.Index(body[section:], "</section>"); offset >= 0 {
			sectionEnd = section + offset
		}
	}
	if mainStart < 0 || mainEnd <= mainStart || section < mainStart || section > mainEnd {
		t.Fatal("PWA install section is not inside main")
	}
	if sectionEnd <= section || button < section || button > sectionEnd || dialog < section || dialog > sectionEnd {
		t.Fatal("PWA install control or instructions are outside the install section")
	}
	if footer >= 0 {
		document, err := xhtml.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatalf("parse public page: %v", err)
		}
		footerNode := findHTMLTag(document, "footer")
		var hasInstallControl func(*xhtml.Node) bool
		hasInstallControl = func(node *xhtml.Node) bool {
			if node.Type == xhtml.ElementNode {
				for _, attribute := range node.Attr {
					if attribute.Key == "data-pwa-install" {
						return true
					}
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if hasInstallControl(child) {
					return true
				}
			}
			return false
		}
		if footerNode != nil && hasInstallControl(footerNode) {
			t.Fatal("PWA install control appears in the footer")
		}
	}
}
