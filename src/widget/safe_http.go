package widget

import (
	"net/http"
	"time"

	"github.com/apimgr/search/src/common/httputil"
	"github.com/apimgr/search/src/common/urlutil"
)

func newWidgetPublicHTTPClient(timeout time.Duration) *http.Client {
	return httputil.RetryingClient(urlutil.NewPublicHTTPSClient(timeout))
}
