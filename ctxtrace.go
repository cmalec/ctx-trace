// Package ctxtrace provides UUIDv7 trace ID generation, storage, and
// propagation for Go services.
//
// Trace IDs are UUIDv7 values: globally unique, time-sortable, and compatible
// with standard UUID tooling. A trace ID travels in a context.Context, which
// covers its full life cycle:
//
//   - [Middleware] makes sure every HTTP request has a trace ID, reusing a
//     valid incoming one when the caller supplies it;
//   - [FromContext] and [FromContextString] read the ID in handlers and
//     elsewhere;
//   - [RoundTripper] and [SetHeader] propagate the ID to downstream services.
//
// # Server
//
// Wrap a handler, or install the middleware in a router:
//
//	http.ListenAndServe(":8080", ctxtrace.Middleware()(mux))
//
// Handlers read the trace ID with [FromContextString] or [FromContext].
//
// # Client
//
//	client := &http.Client{Transport: ctxtrace.RoundTripper(nil)}
//
// Every request made with client carries the trace ID from its context to the
// downstream service.
//
// # Background work
//
//	ctx = ctxtrace.WithID(ctx, ctxtrace.NewID())
//
// # Trust model
//
// Trace IDs taken from incoming request headers are untrusted: they must parse
// as a UUID and pass the validator configured with [WithValidator] (UUIDv7 by
// default) before they are accepted. IDs produced by the generator configured
// with [WithGenerator] are trusted: they are used as-is and never validated.
//
// Only UUID trace IDs are supported. [WithValidator] can accept UUID versions
// other than 7 when interoperability requires it.
package ctxtrace

import (
	"context"

	"github.com/google/uuid"
)

// contextKey is an unexported type for context keys defined in this package,
// avoiding collisions with keys defined elsewhere.
type contextKey struct{}

// idKey is the context key under which trace IDs are stored.
var idKey contextKey

// NewID returns a new UUIDv7 trace ID. It is the generator used by default.
//
// NewID returns uuid.Nil only if the system random source fails, which cannot
// happen on the platforms Go supports (crypto/rand.Read never fails as of
// Go 1.24).
func NewID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil
	}
	return id
}

// WithID returns a copy of ctx that carries id. If id is uuid.Nil, ctx is
// returned unchanged, so [FromContext] never reports a nil ID as present.
func WithID(ctx context.Context, id uuid.UUID) context.Context {
	if id == uuid.Nil {
		return ctx
	}
	return context.WithValue(ctx, idKey, id)
}

// FromContext returns the trace ID carried by ctx. The boolean reports whether
// ctx carries one, so FromContext never returns uuid.Nil together with true.
func FromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(idKey).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
}

// FromContextString returns the trace ID carried by ctx in canonical lowercase
// form, or "" if ctx carries none.
func FromContextString(ctx context.Context) string {
	id, ok := FromContext(ctx)
	if !ok {
		return ""
	}
	return id.String()
}
