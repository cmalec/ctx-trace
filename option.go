package ctxtrace

import (
	"net/http"

	"github.com/google/uuid"
)

// Option configures [Middleware] and [RoundTripper]. Options are applied in
// order: a later option overrides an earlier one.
//
// The interface is sealed, so only options provided by this package can be
// used.
type Option interface {
	apply(*config)
}

// optionFunc adapts a function to an Option.
type optionFunc func(*config)

func (f optionFunc) apply(c *config) { f(c) }

// WithAcceptHeaders sets the incoming request headers that are checked for an
// existing trace ID, in order of precedence. The first value that parses as a
// UUID and passes the validator (see [WithValidator]) is accepted; the
// remaining headers are ignored. The default is "X-Request-Id", "TraceId", and
// "X-Trace-Id".
//
// WithAcceptHeaders() with no arguments disables accepting incoming IDs, so
// every request gets a freshly generated one.
func WithAcceptHeaders(names ...string) Option {
	return optionFunc(func(c *config) {
		c.acceptHeaders = canonicalHeaders(names)
	})
}

// WithPropagateHeaders sets the request headers that [RoundTripper] and
// [SetHeader] use to propagate the trace ID to downstream services. The
// default is "X-Request-Id".
//
// WithPropagateHeaders() with no arguments disables propagation.
func WithPropagateHeaders(names ...string) Option {
	return optionFunc(func(c *config) {
		c.propagateHeaders = canonicalHeaders(names)
	})
}

// WithResponseHeader sets the response header that [Middleware] writes the
// canonical trace ID to. The name is canonicalized with
// [http.CanonicalHeaderKey]. The default is "X-Request-Id".
//
// WithResponseHeader("") disables writing a response header. A name that is
// not a valid HTTP header field name is passed through unchanged and is
// dropped by net/http when the response is written.
func WithResponseHeader(name string) Option {
	return optionFunc(func(c *config) {
		if name == "" {
			c.responseHeader = ""
			return
		}
		c.responseHeader = http.CanonicalHeaderKey(name)
	})
}

// WithSkipPaths sets the request URL paths (exact matches, ignoring the query
// string) that [Middleware] and [RoundTripper] pass through untouched: no
// trace ID is read, generated, written, or propagated. The default is no skip
// paths.
//
// WithSkipPaths() with no arguments clears the list.
func WithSkipPaths(paths ...string) Option {
	return optionFunc(func(c *config) {
		c.skipPaths = make(map[string]struct{}, len(paths))
		for _, path := range paths {
			if path != "" {
				c.skipPaths[path] = struct{}{}
			}
		}
	})
}

// WithSkipFunc sets a predicate that skips a request when it reports true,
// with the same effect as [WithSkipPaths]. A nil function is ignored.
func WithSkipFunc(fn func(*http.Request) bool) Option {
	return optionFunc(func(c *config) {
		if fn != nil {
			c.skipFunc = fn
		}
	})
}

// WithGenerator sets the function used to generate a trace ID when no
// acceptable ID is available. The default is [NewID]. The function must be
// safe for concurrent use and should not return uuid.Nil; a nil result leaves
// the request untraced.
//
// Generated IDs are trusted and are not passed to the validator.
func WithGenerator(fn func() uuid.UUID) Option {
	return optionFunc(func(c *config) {
		if fn != nil {
			c.generator = fn
		}
	})
}

// WithValidator sets the predicate that decides whether an incoming trace ID
// is acceptable. It is called only with UUIDs that have already been parsed
// successfully, and applies to IDs taken from incoming headers and from the
// request context. The default, validID, accepts UUIDv7 values with RFC 4122
// variant bits.
func WithValidator(fn func(uuid.UUID) bool) Option {
	return optionFunc(func(c *config) {
		if fn != nil {
			c.validator = fn
		}
	})
}
