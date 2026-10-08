package ctxtrace_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/cmalec/ctx-trace"
)

func TestNewID(t *testing.T) {
	t.Parallel()

	id := ctxtrace.NewID()
	requireV7(t, id)
	if got := len(id.String()); got != 36 {
		t.Errorf("len(NewID().String()) = %d, want 36", got)
	}

	const n = 1000
	seen := make(map[uuid.UUID]struct{}, n)
	prev := id
	for range n {
		id := ctxtrace.NewID()
		requireV7(t, id)
		if _, dup := seen[id]; dup {
			t.Fatalf("NewID returned duplicate ID %s", id)
		}
		seen[id] = struct{}{}
		if prev.String() >= id.String() {
			t.Fatalf("NewID is not time-sortable: %s generated after %s", id, prev)
		}
		prev = id
	}
}

func TestWithIDFromContext(t *testing.T) {
	t.Parallel()

	t.Run("absent", func(t *testing.T) {
		t.Parallel()

		if id, ok := ctxtrace.FromContext(context.Background()); ok || id != uuid.Nil {
			t.Errorf("FromContext(empty) = (%s, %t), want (uuid.Nil, false)", id, ok)
		}
	})

	t.Run("present", func(t *testing.T) {
		t.Parallel()

		ctx := ctxtrace.WithID(context.Background(), testID)
		if id, ok := ctxtrace.FromContext(ctx); !ok || id != testID {
			t.Errorf("FromContext = (%s, %t), want (%s, true)", id, ok, testID)
		}
	})

	t.Run("nil ID is ignored", func(t *testing.T) {
		t.Parallel()

		ctx := ctxtrace.WithID(context.Background(), uuid.Nil)
		if id, ok := ctxtrace.FromContext(ctx); ok || id != uuid.Nil {
			t.Errorf("FromContext = (%s, %t), want (uuid.Nil, false)", id, ok)
		}
	})

	t.Run("last ID wins", func(t *testing.T) {
		t.Parallel()

		ctx := ctxtrace.WithID(ctxtrace.WithID(context.Background(), testID), otherID)
		if id, ok := ctxtrace.FromContext(ctx); !ok || id != otherID {
			t.Errorf("FromContext = (%s, %t), want (%s, true)", id, ok, otherID)
		}
	})

	t.Run("parent context is not modified", func(t *testing.T) {
		t.Parallel()

		parent := ctxtrace.WithID(context.Background(), testID)
		_ = ctxtrace.WithID(parent, otherID)
		if id, _ := ctxtrace.FromContext(parent); id != testID {
			t.Errorf("parent ID = %s, want %s", id, testID)
		}
	})
}

func TestFromContextString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"absent", context.Background(), ""},
		{"present", ctxtrace.WithID(context.Background(), testID), testIDStr},
		{"nil ID", ctxtrace.WithID(context.Background(), uuid.Nil), ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ctxtrace.FromContextString(tt.ctx); got != tt.want {
				t.Errorf("FromContextString = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSetHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     context.Context
		headers []string
		want    map[string]string
	}{
		{
			name: "default header",
			ctx:  ctxtrace.WithID(context.Background(), testID),
			want: map[string]string{"X-Request-Id": testIDStr},
		},
		{
			name:    "custom headers",
			ctx:     ctxtrace.WithID(context.Background(), testID),
			headers: []string{"X-Trace-Id", "TraceId"},
			want:    map[string]string{"X-Trace-Id": testIDStr, "Traceid": testIDStr},
		},
		{
			name:    "empty header name is ignored",
			ctx:     ctxtrace.WithID(context.Background(), testID),
			headers: []string{"", "X-Request-Id"},
			want:    map[string]string{"X-Request-Id": testIDStr},
		},
		{
			name: "no ID leaves the request untouched",
			ctx:  context.Background(),
			want: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/api", nil)
			ctxtrace.SetHeader(tt.ctx, req, tt.headers...)

			if len(req.Header) != len(tt.want) {
				t.Errorf("headers = %v, want %v", req.Header, tt.want)
			}
			for name, want := range tt.want {
				if got := req.Header.Get(name); got != want {
					t.Errorf("header %s = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestSetHeaderOverwritesExistingValue(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api", nil)
	req.Header.Set("X-Request-Id", "stale")

	ctxtrace.SetHeader(ctxtrace.WithID(context.Background(), testID), req)

	if got := req.Header.Get("X-Request-Id"); got != testIDStr {
		t.Errorf("X-Request-Id = %q, want %q", got, testIDStr)
	}
}

func TestSetHeaderNilHeaderMap(t *testing.T) {
	t.Parallel()

	req := &http.Request{}
	ctxtrace.SetHeader(ctxtrace.WithID(context.Background(), testID), req)

	if got := req.Header.Get("X-Request-Id"); got != testIDStr {
		t.Errorf("X-Request-Id = %q, want %q", got, testIDStr)
	}
}
