package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoggingRecordsRequest(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot) // 418: distinct from the 200 default
	})
	req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	req.Header.Set(HeaderRequestID, "log-test-id")
	// Compose as in production: RequestID outermost so Logging can read the
	// ID from the request context.
	RequestID(Logging(logger, next)).ServeHTTP(httptest.NewRecorder(), req)

	log := buf.String()
	for _, want := range []string{
		"request",
		"method=GET",
		"path=/api/users",
		"status=418",
		"duration=",
		"request_id=log-test-id",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log %q does not contain %q", log, want)
		}
	}
}

func TestLoggingDefaultsTo200(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok")) // no explicit WriteHeader
	})
	Logging(logger, next).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))

	if !strings.Contains(buf.String(), "status=200") {
		t.Errorf("log %q does not contain status=200", buf.String())
	}
}
