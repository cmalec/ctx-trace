package ctxtrace

import (
	"context"
	"net/http"
)

// RoundTripper returns an http.RoundTripper that copies the trace ID from the
// request context into the headers configured with [WithPropagateHeaders]
// ("X-Request-Id" by default).
//
// Requests that have no trace ID in their context, or whose path is skipped
// with [WithSkipPaths] or [WithSkipFunc], are forwarded to base unchanged.
// Otherwise base receives a clone of the request; the caller's request and its
// headers are never modified.
//
// If base is nil, http.DefaultTransport is used. If no propagation headers are
// configured, RoundTripper returns base itself.
//
// RoundTripper is safe for concurrent use.
//
// Usage:
//
//	client := &http.Client{Transport: ctxtrace.RoundTripper(nil)}
//	// or wrap an existing transport:
//	transport := ctxtrace.RoundTripper(http.DefaultTransport)
func RoundTripper(base http.RoundTripper, opts ...Option) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	cfg := newConfig(opts)
	if len(cfg.propagateHeaders) == 0 {
		return base
	}
	return &roundTripper{base: base, cfg: cfg}
}

type roundTripper struct {
	base http.RoundTripper
	cfg  *config
}

func (t *roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	id, ok := FromContext(req.Context())
	if !ok || t.cfg.skip(req) {
		return t.base.RoundTrip(req)
	}
	req = req.Clone(req.Context())
	if req.Header == nil {
		req.Header = make(http.Header, len(t.cfg.propagateHeaders))
	}
	s := id.String()
	for _, name := range t.cfg.propagateHeaders {
		req.Header.Set(name, s)
	}
	return t.base.RoundTrip(req)
}

// SetHeader sets the trace ID carried by ctx on req, as the manual counterpart
// of [RoundTripper]. If ctx carries no trace ID, SetHeader does nothing.
//
// headers optionally selects the header names to set; if none are given, the
// default "X-Request-Id" is used. Existing values are overwritten.
func SetHeader(ctx context.Context, req *http.Request, headers ...string) {
	id, ok := FromContext(ctx)
	if !ok {
		return
	}
	if len(headers) == 0 {
		headers = defaultPropagateHeaders
	}
	if req.Header == nil {
		req.Header = make(http.Header, len(headers))
	}
	s := id.String()
	for _, name := range headers {
		if name != "" {
			req.Header.Set(name, s)
		}
	}
}
