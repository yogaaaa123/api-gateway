package middleware

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestRequestIDGenerated(t *testing.T) {
	var ctxID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxID = RequestIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	w := httptest.NewRecorder()
	RequestID(next).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))

	id := w.Header().Get(HeaderRequestID)
	if id == "" {
		t.Fatal("response X-Request-ID missing")
	}
	if !uuidPattern.MatchString(id) {
		t.Errorf("generated ID %q is not a valid UUIDv4", id)
	}
	if ctxID != id {
		t.Errorf("context ID %q does not match response header %q", ctxID, id)
	}
}

func TestRequestIDPreserved(t *testing.T) {
	incoming := "client-supplied-id"
	var seenInContext string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenInContext = RequestIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(HeaderRequestID, incoming)
	w := httptest.NewRecorder()
	RequestID(next).ServeHTTP(w, req)

	if got := w.Header().Get(HeaderRequestID); got != incoming {
		t.Errorf("response ID = %q, want incoming %q preserved", got, incoming)
	}
	if seenInContext != incoming {
		t.Errorf("context ID = %q, want %q", seenInContext, incoming)
	}
}

func TestRequestIDUnique(t *testing.T) {
	ids := make(map[string]struct{})
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for i := 0; i < 100; i++ {
		w := httptest.NewRecorder()
		RequestID(next).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
		id := w.Header().Get(HeaderRequestID)
		if _, dup := ids[id]; dup {
			t.Fatalf("duplicate request ID generated: %s", id)
		}
		ids[id] = struct{}{}
	}
}
