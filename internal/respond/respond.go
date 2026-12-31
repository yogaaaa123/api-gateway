// Package respond writes JSON HTTP responses.
package respond

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// JSON writes v as a JSON response body with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// Encoding can only fail if the client disconnects mid-response;
	// there is nothing useful to do at that point.
	_ = json.NewEncoder(w).Encode(v)
}

// Error writes a JSON error response of the form {"error": msg}.
func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// Errorf is Error with a formatted message.
func Errorf(w http.ResponseWriter, status int, format string, args ...any) {
	Error(w, status, fmt.Sprintf(format, args...))
}
