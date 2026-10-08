# ctx-trace

Trace ID generation, storage, and propagation for Go HTTP services. Trace IDs
are [UUIDv7](https://www.rfc-editor.org/rfc/rfc9562): globally unique,
time-sortable, and compatible with standard UUID tooling.

## Install

```sh
go get github.com/cmalec/ctx-trace
```

The package name is `ctxtrace`:

```go
import "github.com/cmalec/ctx-trace"
```

## Server

`Middleware` ensures every request has a trace ID. It accepts a valid incoming
ID from the configured request headers, reuses an ID already present in the
request context, or generates a new UUIDv7. The ID is stored in the request
context and echoed in the `X-Request-Id` response header.

```go
mux := http.NewServeMux()
mux.HandleFunc("/users/{id}", handleUser)

http.ListenAndServe(":8080", ctxtrace.Middleware()(mux))
```

Handlers read the ID from the request context:

```go
func handleUser(w http.ResponseWriter, r *http.Request) {
	id, ok := ctxtrace.FromContext(r.Context())
	if !ok {
		// Middleware always installs an ID on traced routes; a missing ID
		// means the route is skipped or the middleware is not installed.
		http.Error(w, "missing trace ID", http.StatusInternalServerError)
		return
	}
	log.Println("trace id:", id)
}
```

Any router that uses `func(http.Handler) http.Handler` middleware works, for
example chi: `r.Use(ctxtrace.Middleware())`.

## Client

Wrap the transport of an `http.Client` to propagate the trace ID downstream:

```go
client := &http.Client{Transport: ctxtrace.RoundTripper(nil)}
```

Or set the header manually on a single request:

```go
req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
ctxtrace.SetHeader(ctx, req)
```

## Background work

```go
ctx := ctxtrace.WithID(context.Background(), ctxtrace.NewID())
```

## Options

| Option | Default | Effect |
| --- | --- | --- |
| `WithResponseHeader(name)` | `X-Request-Id` | Response header carrying the ID; `""` disables it |
| `WithAcceptHeaders(names...)` | `X-Request-Id`, `TraceId`, `X-Trace-Id` | Incoming headers checked, in order; no arguments disables acceptance |
| `WithPropagateHeaders(names...)` | `X-Request-Id` | Headers set on outgoing requests; no arguments disables propagation |
| `WithSkipPaths(paths...)` | none | Exact URL paths passed through untouched |
| `WithSkipFunc(fn)` | none | Predicate for skipping requests |
| `WithGenerator(fn)` | `NewID` | Trace ID generator |
| `WithValidator(fn)` | UUIDv7 | Accepts or rejects incoming IDs |

Options apply in order; a later option overrides an earlier one.

## Behavior

- Incoming IDs are untrusted. They must parse as a UUID and pass the validator
  (UUIDv7 with RFC 4122 variant bits by default). IDs your generator produces
  are trusted and used as-is.
- The response header always carries the canonical lowercase form of the ID, so
  the echoed value is safe regardless of the incoming representation (uppercase,
  `urn:uuid:`, braced, and 32-hex-digit forms are accepted).
- The middleware is safe for concurrent use and can be installed more than
  once: a nested instance reuses the ID the outer one stored in the context.
- `RoundTripper` clones the request before adding headers; the caller's request
  is never modified.

## Development

```sh
go test -race ./...
go test -fuzz=FuzzAcceptID ./...
```

## License

MIT — see [LICENSE](LICENSE).
