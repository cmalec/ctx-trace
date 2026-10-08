package ctxtrace_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cmalec/ctx-trace"
)

func BenchmarkMiddleware(b *testing.B) {
	handler := ctxtrace.Middleware()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/42", nil)

	b.ReportAllocs()
	for b.Loop() {
		// A fresh recorder per iteration: a reused one accumulates state
		// across iterations.
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func BenchmarkMiddlewareIncoming(b *testing.B) {
	handler := ctxtrace.Middleware()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/42", nil)
	req.Header.Set("X-Request-Id", testIDStr)

	b.ReportAllocs()
	for b.Loop() {
		// A fresh recorder per iteration: a reused one accumulates state
		// across iterations.
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func BenchmarkRoundTripper(b *testing.B) {
	req, err := http.NewRequestWithContext(
		ctxtrace.WithID(context.Background(), testID),
		http.MethodGet,
		"http://downstream.test/api",
		nil,
	)
	if err != nil {
		b.Fatal(err)
	}
	rt := ctxtrace.RoundTripper(&capturingTransport{})

	b.ReportAllocs()
	for b.Loop() {
		if _, err := rt.RoundTrip(req); err != nil {
			b.Fatal(err)
		}
	}
}
