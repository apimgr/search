package server

import (
	"net/http"

	"github.com/apimgr/search/src/common/hubpages"
)

type HubPage = hubpages.Page

func (s *Server) preferencesPages() []HubPage {
	return hubpages.Preferences(s.currentOwnerManager() != nil)
}

func (s *Server) helpPages(r *http.Request) []HubPage {
	return hubpages.Help(s.apiHandler != nil)
}
