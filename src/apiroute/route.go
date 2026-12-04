package apiroute

import "net/http"

// Route is the shared declaration consumed by the router, API documentation,
// llms.txt, and the text serializer.
type Route struct {
	Method              string
	Path                string
	PathParams          any
	OperationID         string
	Summary             string
	Description         string
	ResponseDescription string
	Tags                []string
	Auth                string
	Listed              bool
	Internal            bool
	DebugOnly           bool
	Request             any
	Response            any
	Primary             string
	Message             string
	Binary              string
	Handler             http.HandlerFunc
}
