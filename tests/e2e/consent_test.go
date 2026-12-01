//go:build e2e

package e2e

import (
	"context"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
)

const (
	essentialConsentCookie = "%7B%22essential%22:true,%22preferences%22:false,%22analytics%22:false,%22timestamp%22:1704067200%7D"
	acceptedConsentCookie  = "%7B%22essential%22:true,%22preferences%22:true,%22analytics%22:false,%22timestamp%22:1704067200%7D"
)

func setEssentialConsent(ctx context.Context) error {
	browser := chromedp.FromContext(ctx)
	if browser == nil || browser.Browser == nil || browser.BrowserContextID == "" {
		return context.Canceled
	}
	executorContext := cdp.WithExecutor(ctx, browser.Browser)
	cookie := &network.CookieParam{
		Name:  "cookie_consent",
		Value: essentialConsentCookie,
		URL:   "http://127.0.0.1/",
		Path:  "/",
	}
	return storage.SetCookies([]*network.CookieParam{cookie}).WithBrowserContextID(browser.BrowserContextID).Do(executorContext)
}

// grantPreferenceConsent gives a test browser the explicit preference consent
// required before it stores theme, language, or project UI cookies.
func grantPreferenceConsent(ctx context.Context, siteURL string) error {
	return network.SetCookie("cookie_consent", acceptedConsentCookie).WithURL(siteURL).WithPath("/").Do(ctx)
}
