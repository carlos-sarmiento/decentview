package server

import (
	_ "embed"
	"net/http"
)

// openAPIPath serves the service's public OpenAPI 3.1 document (first-party
// well-known standard) with no authentication.
const (
	openAPIPath         = "/.well-known/openapi.json"
	openAPICacheControl = "public, max-age=300"
)

//go:embed openapi.json
var openAPIDocument []byte

func handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", openAPICacheControl)
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		w.Write(openAPIDocument)
	}
}
