package ctxtrace

import (
	"net/http"
	"slices"

	"github.com/google/uuid"
)

// Defaults for the options in option.go.
var (
	defaultAcceptHeaders    = []string{"X-Request-Id", "TraceId", "X-Trace-Id"}
	defaultPropagateHeaders = []string{"X-Request-Id"}
)

const (
	defaultResponseHeader = "X-Request-Id"

	// maxIDLen bounds the length of incoming trace IDs before they are parsed.
	// The longest representation accepted by uuid.Parse is the urn:uuid: form.
	maxIDLen = len("urn:uuid:") + 36
)

// config is the compiled, immutable configuration shared by the middleware and
// round tripper built from a set of options.
type config struct {
	responseHeader   string
	acceptHeaders    []string
	propagateHeaders []string
	skipPaths        map[string]struct{}
	skipFunc         func(*http.Request) bool
	generator        func() uuid.UUID
	validator        func(uuid.UUID) bool
}

// newConfig applies opts on top of the defaults.
func newConfig(opts []Option) *config {
	c := &config{
		responseHeader:   defaultResponseHeader,
		acceptHeaders:    slices.Clone(defaultAcceptHeaders),
		propagateHeaders: slices.Clone(defaultPropagateHeaders),
		generator:        NewID,
		validator:        validID,
	}
	for _, opt := range opts {
		if opt != nil {
			opt.apply(c)
		}
	}
	return c
}

// skip reports whether r must be passed through untouched.
func (c *config) skip(r *http.Request) bool {
	if _, ok := c.skipPaths[r.URL.Path]; ok {
		return true
	}
	return c.skipFunc != nil && c.skipFunc(r)
}

// acceptID reports whether s is an acceptable incoming trace ID.
func (c *config) acceptID(s string) (uuid.UUID, bool) {
	id, ok := parseID(s)
	if !ok || !c.validator(id) {
		return uuid.Nil, false
	}
	return id, true
}

// resolve returns the trace ID for r: the first acceptable ID among the accept
// headers, the ID carried by r's context, or a newly generated one. The
// boolean is false only when the generator returned uuid.Nil.
func (c *config) resolve(r *http.Request) (uuid.UUID, bool) {
	for _, name := range c.acceptHeaders {
		if id, ok := c.acceptID(r.Header.Get(name)); ok {
			return id, true
		}
	}
	if id, ok := FromContext(r.Context()); ok && c.validator(id) {
		return id, true
	}
	id := c.generator()
	return id, id != uuid.Nil
}

// parseID parses s as a UUID, rejecting over-long input before doing any work.
func parseID(s string) (uuid.UUID, bool) {
	if len(s) == 0 || len(s) > maxIDLen {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

// validID reports whether id is a UUIDv7 with RFC 4122 variant bits, the only
// version accepted by default (RFC 9562).
func validID(id uuid.UUID) bool {
	return id.Version() == 7 && id.Variant() == uuid.RFC4122
}

// canonicalHeaders returns names in canonical MIME header form with empty
// names removed. The result is never nil.
func canonicalHeaders(names []string) []string {
	canonical := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		canonical = append(canonical, http.CanonicalHeaderKey(name))
	}
	return canonical
}
