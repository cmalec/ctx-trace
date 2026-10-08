package ctxtrace_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/cmalec/ctx-trace"
)

func TestMiddlewareGeneratesID(t *testing.T) {
	t.Parallel()

	// "/" and "/metrics" are traced too: no skip paths are configured by default.
	for _, path := range []string{"/", "/metrics", "/api/v1/users"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			rec, id := serve(t, httptest.NewRequest(http.MethodGet, path, nil))

			requireV7(t, id)
			if got := rec.Header().Get("X-Request-Id"); got != id.String() {
				t.Errorf("response header = %q, want %q", got, id.String())
			}
		})
	}
}

func TestMiddlewareAcceptsIncoming(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		header string
		value  string
	}{
		{"x-request-id", "X-Request-Id", testIDStr},
		{"traceid", "TraceId", testIDStr},
		{"x-trace-id", "X-Trace-Id", testIDStr},
		{"uppercase", "X-Request-Id", strings.ToUpper(testIDStr)},
		{"plain hex", "X-Request-Id", strings.ReplaceAll(testIDStr, "-", "")},
		{"braced", "X-Request-Id", "{" + testIDStr + "}"},
		{"urn", "X-Request-Id", "urn:uuid:" + testIDStr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
			req.Header.Set(tt.header, tt.value)

			rec, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(otherID)))

			if id != testID {
				t.Errorf("context ID = %s, want accepted incoming ID %s", id, testID)
			}
			if got := rec.Header().Get("X-Request-Id"); got != testIDStr {
				t.Errorf("response header = %q, want canonical %q", got, testIDStr)
			}
		})
	}
}

func TestMiddlewareAcceptPriority(t *testing.T) {
	t.Parallel()

	t.Run("first configured header wins", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Trace-Id", otherIDStr)
		req.Header.Set("X-Request-Id", testIDStr)

		_, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(uuid.Nil)))

		if id != testID {
			t.Errorf("context ID = %s, want first accept header value %s", id, testID)
		}
	})

	t.Run("invalid value falls through to the next header", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Request-Id", "not-a-uuid")
		req.Header.Set("TraceId", testIDStr)

		_, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(otherID)))

		if id != testID {
			t.Errorf("context ID = %s, want %s", id, testID)
		}
	})

	t.Run("custom order", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-A", testIDStr)
		req.Header.Set("X-B", otherIDStr)

		opts := []ctxtrace.Option{
			ctxtrace.WithAcceptHeaders("X-B", "X-A"),
			ctxtrace.WithGenerator(constGenerator(uuid.Nil)),
		}
		_, id := serve(t, req, opts...)

		if id != otherID {
			t.Errorf("context ID = %s, want %s", id, otherID)
		}
	})

	t.Run("accept header wins over context ID", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Request-Id", testIDStr)
		req = req.WithContext(ctxtrace.WithID(req.Context(), otherID))

		_, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(uuid.Nil)))

		if id != testID {
			t.Errorf("context ID = %s, want header value %s", id, testID)
		}
	})
}

func TestMiddlewareRejectsIncoming(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
	}{
		{"UUIDv4", "9f4b2c3d-5e6f-4a1b-8c2d-3e4f5a6b7c8d"},
		{"UUIDv7 with non-RFC4122 variant", "01936d7a-7b4c-7000-c000-000000000002"},
		{"nil UUID", uuid.Nil.String()},
		{"garbage", "not-a-uuid"},
		{"truncated", "01936d7a-7b4c-7890-abcd-ef123456789"},
		{"header injection", testIDStr + "\r\nX-Evil: 1"},
		{"empty", ""},
		{"padded", " " + testIDStr},
		{"45 bytes without urn prefix", strings.Repeat("a", 45)},
		{"46 bytes", strings.Repeat("a", 46)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/x", nil)
			req.Header.Set("X-Request-Id", tt.value)

			rec, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(otherID)))

			if id != otherID {
				t.Errorf("context ID = %s, want generated %s", id, otherID)
			}
			if got := rec.Header().Get("X-Request-Id"); got != otherIDStr {
				t.Errorf("response header = %q, want generated %q", got, otherIDStr)
			}
		})
	}
}

func TestMiddlewareReusesContextID(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req = req.WithContext(ctxtrace.WithID(req.Context(), testID))

	rec, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(otherID)))

	if id != testID {
		t.Errorf("context ID = %s, want reused %s", id, testID)
	}
	if got := rec.Header().Get("X-Request-Id"); got != testIDStr {
		t.Errorf("response header = %q, want %q", got, testIDStr)
	}
}

func TestMiddlewareReplacesInvalidContextID(t *testing.T) {
	t.Parallel()

	v4 := uuid.MustParse("9f4b2c3d-5e6f-4a1b-8c2d-3e4f5a6b7c8d")
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req = req.WithContext(ctxtrace.WithID(req.Context(), v4))

	_, id := serve(t, req, ctxtrace.WithGenerator(constGenerator(otherID)))

	if id != otherID {
		t.Errorf("context ID = %s, want generated %s", id, otherID)
	}
}

func TestMiddlewareResponseHeader(t *testing.T) {
	t.Parallel()

	t.Run("custom name is canonicalized", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Request-Id", testIDStr)

		rec, _ := serve(t, req, ctxtrace.WithResponseHeader("x-trace-id"))

		if got := rec.Header().Get("X-Trace-Id"); got != testIDStr {
			t.Errorf("X-Trace-Id = %q, want %q", got, testIDStr)
		}
		if got := rec.Header().Get("X-Request-Id"); got != "" {
			t.Errorf("X-Request-Id = %q, want empty", got)
		}
	})

	t.Run("empty name disables the response header", func(t *testing.T) {
		t.Parallel()

		rec, id := serve(t, httptest.NewRequest(http.MethodGet, "/x", nil), ctxtrace.WithResponseHeader(""))

		requireV7(t, id)
		if len(rec.Header()) != 0 {
			t.Errorf("response headers = %v, want none", rec.Header())
		}
	})
}

func TestMiddlewareSkipPaths(t *testing.T) {
	t.Parallel()

	t.Run("skipped request is untouched", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		req.Header.Set("X-Request-Id", testIDStr)

		rec, id := serve(t, req, ctxtrace.WithSkipPaths("/metrics"))

		if id != uuid.Nil {
			t.Errorf("context ID = %s, want none", id)
		}
		if got := rec.Header().Get("X-Request-Id"); got != "" {
			t.Errorf("response header = %q, want empty", got)
		}
	})

	t.Run("a later empty list clears earlier paths", func(t *testing.T) {
		t.Parallel()

		_, id := serve(t, httptest.NewRequest(http.MethodGet, "/metrics", nil),
			ctxtrace.WithSkipPaths("/metrics"), ctxtrace.WithSkipPaths())

		requireV7(t, id)
	})

	tests := []struct {
		name     string
		path     string
		skip     []string
		wantSkip bool
	}{
		{"exact match", "/metrics", []string{"/metrics"}, true},
		{"query string is ignored", "/metrics?debug=1", []string{"/metrics"}, true},
		{"not a prefix match", "/metrics/extra", []string{"/metrics"}, false},
		{"unrelated path", "/api", []string{"/metrics"}, false},
		{"empty list skips nothing", "/", []string{}, false},
		{"matching is case-sensitive", "/Metrics", []string{"/metrics"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec, id := serve(t, httptest.NewRequest(http.MethodGet, tt.path, nil), ctxtrace.WithSkipPaths(tt.skip...))

			if tt.wantSkip {
				if id != uuid.Nil {
					t.Errorf("context ID = %s, want none for a skipped path", id)
				}
				if got := rec.Header().Get("X-Request-Id"); got != "" {
					t.Errorf("response header = %q, want empty for a skipped path", got)
				}
				return
			}
			requireV7(t, id)
			if got := rec.Header().Get("X-Request-Id"); got != id.String() {
				t.Errorf("response header = %q, want %q", got, id.String())
			}
		})
	}
}

func TestMiddlewareSkipFunc(t *testing.T) {
	t.Parallel()

	staticPrefix := func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/static/") }

	tests := []struct {
		name     string
		path     string
		opts     []ctxtrace.Option
		wantSkip bool
	}{
		{"skipped by func", "/static/app.js", []ctxtrace.Option{ctxtrace.WithSkipFunc(staticPrefix)}, true},
		{"not skipped by func", "/api", []ctxtrace.Option{ctxtrace.WithSkipFunc(staticPrefix)}, false},
		{"func skips even when paths do not match", "/static/app.js", []ctxtrace.Option{ctxtrace.WithSkipPaths("/metrics"), ctxtrace.WithSkipFunc(staticPrefix)}, true},
		{"paths skip even when func does not match", "/metrics", []ctxtrace.Option{ctxtrace.WithSkipPaths("/metrics"), ctxtrace.WithSkipFunc(staticPrefix)}, true},
		{"neither matches", "/api", []ctxtrace.Option{ctxtrace.WithSkipPaths("/metrics"), ctxtrace.WithSkipFunc(staticPrefix)}, false},
		{"nil func is ignored", "/api", []ctxtrace.Option{ctxtrace.WithSkipFunc(nil)}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec, id := serve(t, httptest.NewRequest(http.MethodGet, tt.path, nil), tt.opts...)

			if tt.wantSkip {
				if id != uuid.Nil {
					t.Errorf("context ID = %s, want none for a skipped request", id)
				}
				if got := rec.Header().Get("X-Request-Id"); got != "" {
					t.Errorf("response header = %q, want empty for a skipped request", got)
				}
				return
			}
			requireV7(t, id)
			if got := rec.Header().Get("X-Request-Id"); got != id.String() {
				t.Errorf("response header = %q, want %q", got, id.String())
			}
		})
	}
}

func TestMiddlewareNilGeneratorResult(t *testing.T) {
	t.Parallel()

	called := false
	handler := ctxtrace.Middleware(ctxtrace.WithGenerator(func() uuid.UUID { return uuid.Nil }))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			if id, ok := ctxtrace.FromContext(r.Context()); ok {
				t.Errorf("context ID = %s, want none", id)
			}
		}),
	)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if !called {
		t.Error("handler was not called")
	}
	if got := rec.Header().Get("X-Request-Id"); got != "" {
		t.Errorf("response header = %q, want empty", got)
	}
}

func TestMiddlewareNestedReuse(t *testing.T) {
	t.Parallel()

	outer := ctxtrace.Middleware(ctxtrace.WithGenerator(constGenerator(testID)))
	inner := ctxtrace.Middleware(ctxtrace.WithGenerator(constGenerator(otherID)))

	var seen uuid.UUID
	h := outer(inner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = ctxtrace.FromContext(r.Context())
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if seen != testID {
		t.Errorf("handler saw %s, want the outer ID %s", seen, testID)
	}
	if got := rec.Header().Get("X-Request-Id"); got != testIDStr {
		t.Errorf("response header = %q, want %q", got, testIDStr)
	}
}

func TestMiddlewareGeneratedIDBypassesValidator(t *testing.T) {
	t.Parallel()

	calls := 0
	rejectAll := func(uuid.UUID) bool {
		calls++
		return false
	}

	rec, id := serve(t, httptest.NewRequest(http.MethodGet, "/x", nil),
		ctxtrace.WithValidator(rejectAll), ctxtrace.WithGenerator(constGenerator(otherID)))

	if id != otherID {
		t.Errorf("context ID = %s, want generated %s", id, otherID)
	}
	if calls != 0 {
		t.Errorf("validator was called %d times for a generated ID, want 0", calls)
	}
	if got := rec.Header().Get("X-Request-Id"); got != otherIDStr {
		t.Errorf("response header = %q, want %q", got, otherIDStr)
	}
}

func TestMiddlewareCustomValidator(t *testing.T) {
	t.Parallel()

	v4 := uuid.MustParse("9f4b2c3d-5e6f-4a1b-8c2d-3e4f5a6b7c8d")

	t.Run("lenient validator accepts UUIDv4", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Request-Id", v4.String())

		acceptAll := func(uuid.UUID) bool { return true }
		_, id := serve(t, req, ctxtrace.WithValidator(acceptAll), ctxtrace.WithGenerator(constGenerator(otherID)))

		if id != v4 {
			t.Errorf("context ID = %s, want accepted %s", id, v4)
		}
	})

	t.Run("rejecting validator replaces context IDs too", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req.Header.Set("X-Request-Id", testIDStr)
		req = req.WithContext(ctxtrace.WithID(req.Context(), testID))

		rejectAll := func(uuid.UUID) bool { return false }
		_, id := serve(t, req, ctxtrace.WithValidator(rejectAll), ctxtrace.WithGenerator(constGenerator(otherID)))

		if id != otherID {
			t.Errorf("context ID = %s, want generated %s", id, otherID)
		}
	})
}

func TestMiddlewareOptionsOrder(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-A", testIDStr)
	req.Header.Set("X-B", otherIDStr)

	// The later WithAcceptHeaders replaces the earlier one.
	_, id := serve(t, req, ctxtrace.WithAcceptHeaders("X-A"), ctxtrace.WithAcceptHeaders("X-B"))

	if id != otherID {
		t.Errorf("context ID = %s, want %s", id, otherID)
	}
}

func TestMiddlewareAcceptDisabled(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Request-Id", testIDStr)

	_, id := serve(t, req, ctxtrace.WithAcceptHeaders(), ctxtrace.WithGenerator(constGenerator(otherID)))

	if id != otherID {
		t.Errorf("context ID = %s, want generated %s", id, otherID)
	}
}

func TestMiddlewareNilOption(t *testing.T) {
	t.Parallel()

	_, id := serve(t, httptest.NewRequest(http.MethodGet, "/x", nil), nil)

	requireV7(t, id)
}

func TestMiddlewareConcurrent(t *testing.T) {
	t.Parallel()

	const workers, perWorker = 16, 50

	var (
		mu  sync.Mutex
		ids = make(map[uuid.UUID]struct{}, workers*perWorker)
	)
	handler := ctxtrace.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := ctxtrace.FromContext(r.Context())
		mu.Lock()
		ids[id] = struct{}{}
		mu.Unlock()
	}))

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range perWorker {
				handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
			}
		}()
	}
	wg.Wait()

	if got := len(ids); got != workers*perWorker {
		t.Errorf("distinct IDs = %d, want %d", got, workers*perWorker)
	}
	for id := range ids {
		requireV7(t, id)
	}
}

func TestMiddlewareDoesNotMutateRequest(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Request-Id", testIDStr)
	before := req.Header.Clone()

	serve(t, req)

	if !reflect.DeepEqual(req.Header, before) {
		t.Errorf("request headers changed:\n got %v\nwant %v", req.Header, before)
	}
	if _, ok := ctxtrace.FromContext(req.Context()); ok {
		t.Error("original request context gained a trace ID")
	}
}
