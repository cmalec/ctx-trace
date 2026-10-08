package ctxtrace_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/cmalec/ctx-trace"
)

// capturingTransport records every request it receives, keeping the most
// recent one in req for convenience.
type capturingTransport struct {
	req  *http.Request
	reqs []*http.Request
	resp *http.Response
	err  error
}

func (c *capturingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.req = r
	c.reqs = append(c.reqs, r)
	if c.resp == nil && c.err == nil {
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	}
	return c.resp, c.err
}

func outgoingRequest(t *testing.T, ctx context.Context) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://downstream.test/api", nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestRoundTripperPropagates(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))

	if _, err := ctxtrace.RoundTripper(base).RoundTrip(req); err != nil {
		t.Fatal(err)
	}

	if got := base.req.Header.Get("X-Request-Id"); got != testIDStr {
		t.Errorf("downstream header = %q, want %q", got, testIDStr)
	}
	if base.req == req {
		t.Error("base received the original request; it must receive a clone")
	}
	if got := req.Header.Get("X-Request-Id"); got != "" {
		t.Errorf("original request was modified: X-Request-Id = %q", got)
	}
	if id, ok := ctxtrace.FromContext(base.req.Context()); !ok || id != testID {
		t.Errorf("downstream context ID = (%s, %t), want (%s, true)", id, ok, testID)
	}
}

func TestRoundTripperWithoutID(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := outgoingRequest(t, context.Background())

	if _, err := ctxtrace.RoundTripper(base).RoundTrip(req); err != nil {
		t.Fatal(err)
	}

	if base.req != req {
		t.Error("a request without a trace ID must be forwarded unchanged")
	}
	if got := base.req.Header.Get("X-Request-Id"); got != "" {
		t.Errorf("X-Request-Id = %q, want empty", got)
	}
}

func TestRoundTripperOverwritesExistingHeader(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))
	req.Header.Set("X-Request-Id", "stale")

	if _, err := ctxtrace.RoundTripper(base).RoundTrip(req); err != nil {
		t.Fatal(err)
	}

	if got := base.req.Header.Get("X-Request-Id"); got != testIDStr {
		t.Errorf("downstream header = %q, want %q", got, testIDStr)
	}
	if got := req.Header.Get("X-Request-Id"); got != "stale" {
		t.Errorf("original request was modified: X-Request-Id = %q, want %q", got, "stale")
	}
}

func TestRoundTripperReplaysSameRequest(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))
	rt := ctxtrace.RoundTripper(base)

	for range 2 {
		if _, err := rt.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
	}

	if len(base.reqs) != 2 {
		t.Fatalf("base received %d requests, want 2", len(base.reqs))
	}
	if base.reqs[0] == base.reqs[1] {
		t.Error("each RoundTrip must receive its own clone")
	}
	for i, r := range base.reqs {
		if r == req {
			t.Errorf("call %d received the original request, not a clone", i+1)
		}
		if got := r.Header.Get("X-Request-Id"); got != testIDStr {
			t.Errorf("call %d downstream header = %q, want %q", i+1, got, testIDStr)
		}
	}
	if got := req.Header.Get("X-Request-Id"); got != "" {
		t.Errorf("original request was modified: X-Request-Id = %q", got)
	}
}

func TestRoundTripperNilHeaderMap(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := &http.Request{
		Method: http.MethodGet,
		URL:    &url.URL{Scheme: "http", Host: "downstream.test", Path: "/api"},
		Header: nil,
	}
	req = req.WithContext(ctxtrace.WithID(context.Background(), testID))

	if _, err := ctxtrace.RoundTripper(base).RoundTrip(req); err != nil {
		t.Fatal(err)
	}

	if got := base.req.Header.Get("X-Request-Id"); got != testIDStr {
		t.Errorf("downstream header = %q, want %q", got, testIDStr)
	}
}

func TestRoundTripperCustomHeaders(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))

	rt := ctxtrace.RoundTripper(base, ctxtrace.WithPropagateHeaders("X-A", "X-B"))
	if _, err := rt.RoundTrip(req); err != nil {
		t.Fatal(err)
	}

	if got := base.req.Header.Get("X-A"); got != testIDStr {
		t.Errorf("X-A = %q, want %q", got, testIDStr)
	}
	if got := base.req.Header.Get("X-B"); got != testIDStr {
		t.Errorf("X-B = %q, want %q", got, testIDStr)
	}
	if got := base.req.Header.Get("X-Request-Id"); got != "" {
		t.Errorf("X-Request-Id = %q, want empty", got)
	}
}

func TestRoundTripperNoPropagateHeaders(t *testing.T) {
	t.Parallel()

	base := &capturingTransport{}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))

	rt := ctxtrace.RoundTripper(base, ctxtrace.WithPropagateHeaders())
	if rt != base {
		t.Error("RoundTripper with no propagation headers must return base unchanged")
	}

	if _, err := rt.RoundTrip(req); err != nil {
		t.Fatal(err)
	}
	if got := base.req.Header.Get("X-Request-Id"); got != "" {
		t.Errorf("X-Request-Id = %q, want empty", got)
	}
	if base.req != req {
		t.Error("request must be forwarded unchanged")
	}
}

func TestRoundTripperSkips(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts []ctxtrace.Option
		want string
	}{
		{"skip path", []ctxtrace.Option{ctxtrace.WithSkipPaths("/api")}, ""},
		{"skip func", []ctxtrace.Option{ctxtrace.WithSkipFunc(func(*http.Request) bool { return true })}, ""},
		{"skip func returns false", []ctxtrace.Option{ctxtrace.WithSkipFunc(func(*http.Request) bool { return false })}, testIDStr},
		{"no skip", []ctxtrace.Option{ctxtrace.WithSkipPaths("/other")}, testIDStr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base := &capturingTransport{}
			req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))

			if _, err := ctxtrace.RoundTripper(base, tt.opts...).RoundTrip(req); err != nil {
				t.Fatal(err)
			}
			if got := base.req.Header.Get("X-Request-Id"); got != tt.want {
				t.Errorf("downstream header = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRoundTripperPassesThroughResponse(t *testing.T) {
	t.Parallel()

	want := &http.Response{
		StatusCode: http.StatusTeapot,
		Header:     http.Header{"X-Foo": {"bar"}},
		Body:       http.NoBody,
	}
	base := &capturingTransport{resp: want}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))

	got, err := ctxtrace.RoundTripper(base).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Error("response was not passed through unchanged")
	}
}

func TestRoundTripperPassesThroughError(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("connection refused")
	base := &capturingTransport{err: sentinel}
	req := outgoingRequest(t, ctxtrace.WithID(context.Background(), testID))

	_, err := ctxtrace.RoundTripper(base).RoundTrip(req)
	if !errors.Is(err, sentinel) {
		t.Errorf("error = %v, want %v", err, sentinel)
	}
}

func TestRoundTripperDefaultTransport(t *testing.T) {
	t.Parallel()

	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get("X-Request-Id")
	}))
	defer srv.Close()

	client := &http.Client{Transport: ctxtrace.RoundTripper(nil)}
	req, err := http.NewRequestWithContext(ctxtrace.WithID(context.Background(), testID), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if id := <-got; id != testIDStr {
		t.Errorf("server saw X-Request-Id = %q, want %q", id, testIDStr)
	}
}
