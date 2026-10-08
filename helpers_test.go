package ctxtrace_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/cmalec/ctx-trace"
)

const (
	testIDStr  = "01936d7a-7b4c-7890-abcd-ef1234567890"
	otherIDStr = "01936d7a-7b4c-7000-8000-000000000001"
)

var (
	testID  = uuid.MustParse(testIDStr)
	otherID = uuid.MustParse(otherIDStr)
)

// requireV7 fails the test if id is not a UUIDv7 with RFC 4122 variant bits.
func requireV7(t *testing.T, id uuid.UUID) {
	t.Helper()
	if id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		t.Fatalf("trace ID %s is not a UUIDv7 with RFC 4122 variant bits", id)
	}
}

// constGenerator returns a generator that always returns id.
func constGenerator(id uuid.UUID) func() uuid.UUID {
	return func() uuid.UUID { return id }
}

// serve runs req through Middleware(opts...) and returns the recorder along
// with the trace ID the wrapped handler observed, or uuid.Nil when the handler
// observed none.
func serve(t *testing.T, req *http.Request, opts ...ctxtrace.Option) (*httptest.ResponseRecorder, uuid.UUID) {
	t.Helper()
	var id uuid.UUID
	h := ctxtrace.Middleware(opts...)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ = ctxtrace.FromContext(r.Context())
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, id
}

// transportFunc adapts a function to an http.RoundTripper.
type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
