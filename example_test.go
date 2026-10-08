package ctxtrace_test

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"

	"github.com/google/uuid"

	"github.com/cmalec/ctx-trace"
)

var exampleID = uuid.MustParse("01936d7a-7b4c-7890-abcd-ef1234567890")

func Example() {
	handler := ctxtrace.Middleware(
		ctxtrace.WithGenerator(func() uuid.UUID { return exampleID }),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("handler sees", ctxtrace.FromContextString(r.Context()))
	}))

	req := httptest.NewRequest(http.MethodGet, "/users/42", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	fmt.Println("response header", rec.Header().Get("X-Request-Id"))
	// Output:
	// handler sees 01936d7a-7b4c-7890-abcd-ef1234567890
	// response header 01936d7a-7b4c-7890-abcd-ef1234567890
}

func ExampleRoundTripper() {
	client := &http.Client{
		Transport: ctxtrace.RoundTripper(transportFunc(func(r *http.Request) (*http.Response, error) {
			fmt.Println("downstream sees", r.Header.Get("X-Request-Id"))
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		})),
	}

	ctx := ctxtrace.WithID(context.Background(), exampleID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", nil)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := client.Do(req); err != nil {
		log.Fatal(err)
	}
	// Output:
	// downstream sees 01936d7a-7b4c-7890-abcd-ef1234567890
}

func ExampleSetHeader() {
	ctx := ctxtrace.WithID(context.Background(), exampleID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", nil)
	if err != nil {
		log.Fatal(err)
	}
	ctxtrace.SetHeader(ctx, req)

	fmt.Println(req.Header.Get("X-Request-Id"))
	// Output:
	// 01936d7a-7b4c-7890-abcd-ef1234567890
}
