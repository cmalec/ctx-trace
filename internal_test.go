package ctxtrace

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestParseID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		in        string
		want      bool
		canonical string
	}{
		{"canonical", "01936d7a-7b4c-7890-abcd-ef1234567890", true, "01936d7a-7b4c-7890-abcd-ef1234567890"},
		{"uppercase", "01936D7A-7B4C-7890-ABCD-EF1234567890", true, "01936d7a-7b4c-7890-abcd-ef1234567890"},
		{"plain hex", "01936d7a7b4c7890abcdef1234567890", true, "01936d7a-7b4c-7890-abcd-ef1234567890"},
		{"braced", "{01936d7a-7b4c-7890-abcd-ef1234567890}", true, "01936d7a-7b4c-7890-abcd-ef1234567890"},
		{"urn", "urn:uuid:01936d7a-7b4c-7890-abcd-ef1234567890", true, "01936d7a-7b4c-7890-abcd-ef1234567890"}, // 45 bytes: the maximum accepted length
		{"nil UUID parses", uuid.Nil.String(), true, uuid.Nil.String()},                                        // version rejection is validID's job
		{"empty", "", false, ""},
		{"too long", strings.Repeat("0", maxIDLen+1), false, ""},
		{"max length without urn prefix", strings.Repeat("0", maxIDLen), false, ""},
		{"truncated", "01936d7a-7b4c-7890-abcd-ef123456789", false, ""},
		{"bad hex", "01936d7a-7b4c-7890-abcd-ef123456789g", false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			id, ok := parseID(tt.in)
			if ok != tt.want {
				t.Fatalf("parseID(%q) ok = %t, want %t", tt.in, ok, tt.want)
			}
			if !tt.want {
				return
			}
			if got := id.String(); got != tt.canonical {
				t.Errorf("parseID(%q).String() = %q, want canonical %q", tt.in, got, tt.canonical)
			}
		})
	}
}

func TestValidID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{"UUIDv7", uuid.MustParse("01936d7a-7b4c-7890-abcd-ef1234567890"), true},
		{"UUIDv7 with Microsoft variant", uuid.MustParse("01936d7a-7b4c-7000-c000-000000000002"), false},
		{"UUIDv7 with NCS variant", uuid.MustParse("01936d7a-7b4c-7000-0000-000000000001"), false},
		{"UUIDv7 with Future variant", uuid.MustParse("01936d7a-7b4c-7000-e000-000000000001"), false},
		{"UUIDv8", uuid.MustParse("01936d7a-7b4c-8000-8000-000000000001"), false},
		{"UUIDv4", uuid.MustParse("9f4b2c3d-5e6f-4a1b-8c2d-3e4f5a6b7c8d"), false},
		{"nil UUID", uuid.Nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := validID(tt.id); got != tt.want {
				t.Errorf("validID(%s) = %t, want %t", tt.id, got, tt.want)
			}
		})
	}
}

func TestCanonicalHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"nil input", nil, []string{}},
		{"canonicalizes", []string{"x-trace-id"}, []string{"X-Trace-Id"}},
		{"drops empty names", []string{"", "TraceId"}, []string{"Traceid"}},
		{"preserves order", []string{"X-B", "X-A"}, []string{"X-B", "X-A"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := canonicalHeaders(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("canonicalHeaders(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestConfigDefaults(t *testing.T) {
	t.Parallel()

	c := newConfig(nil)

	if c.responseHeader != "X-Request-Id" {
		t.Errorf("responseHeader = %q, want %q", c.responseHeader, "X-Request-Id")
	}
	if want := []string{"X-Request-Id", "TraceId", "X-Trace-Id"}; !slices.Equal(c.acceptHeaders, want) {
		t.Errorf("acceptHeaders = %v, want %v", c.acceptHeaders, want)
	}
	if want := []string{"X-Request-Id"}; !slices.Equal(c.propagateHeaders, want) {
		t.Errorf("propagateHeaders = %v, want %v", c.propagateHeaders, want)
	}
	if len(c.skipPaths) != 0 || c.skipFunc != nil {
		t.Error("default config must not skip any request")
	}
	if id := c.generator(); !validID(id) {
		t.Errorf("generator() = %s, want a UUIDv7", id)
	}
	if !c.validator(uuid.MustParse("01936d7a-7b4c-7890-abcd-ef1234567890")) {
		t.Error("validator must accept UUIDv7")
	}
	if c.validator(uuid.New()) {
		t.Error("validator must reject UUIDv4")
	}
}

func TestNilOptionsIgnored(t *testing.T) {
	t.Parallel()

	c := newConfig([]Option{WithGenerator(nil), WithValidator(nil), WithSkipFunc(nil)})

	if id := c.generator(); !validID(id) {
		t.Errorf("generator() = %s, want the default UUIDv7 generator", id)
	}
	if !c.validator(uuid.MustParse("01936d7a-7b4c-7890-abcd-ef1234567890")) {
		t.Error("validator must still be the default (accept UUIDv7)")
	}
	if c.validator(uuid.New()) {
		t.Error("validator must still be the default (reject UUIDv4)")
	}
	if c.skipFunc != nil {
		t.Error("a nil skip func must be ignored")
	}
}

func FuzzAcceptID(f *testing.F) {
	seeds := []string{
		"",
		"01936d7a-7b4c-7890-abcd-ef1234567890",
		"01936D7A-7B4C-7890-ABCD-EF1234567890",
		"01936d7a7b4c7890abcdef1234567890",
		"{01936d7a-7b4c-7890-abcd-ef1234567890}",
		"urn:uuid:01936d7a-7b4c-7890-abcd-ef1234567890",
		"not-a-uuid",
		strings.Repeat("a", maxIDLen+1),
		"01936d7a-7b4c-7890-abcd-ef1234567890\r\nX-Evil: 1",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	c := newConfig(nil)
	f.Fuzz(func(t *testing.T, s string) {
		id, ok := c.acceptID(s)
		if !ok {
			return
		}
		if len(s) > maxIDLen {
			t.Fatalf("accepted %d-byte input %q", len(s), s)
		}
		if id.Version() != 7 || id.Variant() != uuid.RFC4122 {
			t.Fatalf("accepted %q as %s, which is not a UUIDv7 with RFC 4122 variant bits", s, id)
		}
		if canonical := id.String(); len(canonical) != 36 {
			t.Fatalf("canonical form %q is %d bytes, want 36", canonical, len(canonical))
		}
	})
}
