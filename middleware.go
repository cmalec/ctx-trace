package ctxtrace

import "net/http"

// Middleware returns net/http middleware that ensures every request carries a
// trace ID.
//
// For each request that is not skipped, the trace ID is resolved in order
// from:
//
//  1. the first value in the configured accept headers that parses as a UUID
//     and passes the configured validator (by default only UUIDv7 is
//     accepted);
//  2. the ID already present in the request context, if it passes the
//     validator;
//  3. the configured generator, otherwise.
//
// The resolved ID is stored in the request context, where handlers retrieve it
// with [FromContext] or [FromContextString], and written to the response header
// configured with [WithResponseHeader] (by default "X-Request-Id"). The
// response header always carries the canonical form of the ID, which may
// differ from the incoming representation. It is set before the wrapped
// handler runs, so the handler can still overwrite or delete it.
//
// Requests skipped with [WithSkipPaths] or [WithSkipFunc] are passed through
// untouched: no header is read or written and no ID is added to the context.
// If the generator returns uuid.Nil, the request is also passed through
// untraced (this cannot happen with the default generator).
//
// Middleware is safe for concurrent use, and can be installed more than once
// in a handler chain: the inner instance reuses the ID that the outer one
// stored in the context.
//
// Basic usage:
//
//	http.ListenAndServe(":8080", ctxtrace.Middleware()(mux))
func Middleware(opts ...Option) func(http.Handler) http.Handler {
	cfg := newConfig(opts)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.skip(r) {
				next.ServeHTTP(w, r)
				return
			}
			id, ok := cfg.resolve(r)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			if cfg.responseHeader != "" {
				w.Header().Set(cfg.responseHeader, id.String())
			}
			next.ServeHTTP(w, r.WithContext(WithID(r.Context(), id)))
		})
	}
}
