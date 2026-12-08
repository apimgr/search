package urlutil

import (
	"net/url"
	"strings"
)

// BuildAPIURL joins a server base URL with a path template, safely substituting
// user-controlled path segments and encoding query parameter values.
func BuildAPIURL(baseURL, path string, pathParams, queryParams map[string]string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	encodedTemplate := path
	for key, value := range pathParams {
		encodedTemplate = strings.ReplaceAll(encodedTemplate, "{"+key+"}", EncodePathSegment(value))
	}
	requestPath, err := url.Parse(encodedTemplate)
	if err != nil || requestPath.IsAbs() || requestPath.Host != "" || requestPath.Fragment != "" {
		return ""
	}
	encodedPath := requestPath.EscapedPath()
	basePath := strings.TrimRight(base.EscapedPath(), "/")
	if !strings.HasPrefix(encodedPath, "/") {
		encodedPath = "/" + encodedPath
	}
	base.RawPath = ""
	base.Path = ""
	fullRawPath := basePath + encodedPath
	fullPath, err := url.PathUnescape(fullRawPath)
	if err != nil {
		return ""
	}
	base.Path = fullPath
	base.RawPath = fullRawPath
	base.RawQuery = requestPath.RawQuery
	if len(queryParams) > 0 {
		values := base.Query()
		for key, value := range queryParams {
			values.Set(key, value)
		}
		base.RawQuery = values.Encode()
	}
	return base.String()
}

// EncodePathSegment encodes one user-controlled URL path segment.
func EncodePathSegment(segment string) string {
	const hex = "0123456789ABCDEF"
	var encoded strings.Builder
	for _, b := range []byte(segment) {
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune("-._~", rune(b)) {
			encoded.WriteByte(b)
			continue
		}
		encoded.WriteByte('%')
		encoded.WriteByte(hex[b>>4])
		encoded.WriteByte(hex[b&0x0f])
	}
	return encoded.String()
}

// EncodeQueryValue encodes one user-controlled URL query value.
func EncodeQueryValue(value string) string {
	return url.QueryEscape(value)
}

// BuildQueryString returns a deterministically encoded query string.
func BuildQueryString(params map[string]string) string {
	values := url.Values{}
	for key, value := range params {
		values.Set(key, value)
	}
	return values.Encode()
}
