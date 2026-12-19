package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/carlos-sarmiento/decentview/internal/store"
)

// newSPATestServer serves the API plus a frontend that would shadow the
// document path if routing fell through to the SPA.
func newSPATestServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("opening store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	frontend := fstest.MapFS{
		"index.html":               {Data: []byte("<!doctype html><title>spa</title>")},
		".well-known/openapi.json": {Data: []byte(`{"shadow":true}`)},
	}
	ts := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), frontend, nil))
	t.Cleanup(ts.Close)
	return ts
}

func request(t *testing.T, method, url string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func TestOpenAPIDocumentIsPublic(t *testing.T) {
	ts := newSPATestServer(t)
	resp, body := request(t, http.MethodGet, ts.URL+openAPIPath)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=300" {
		t.Fatalf("Cache-Control = %q", got)
	}
	var doc struct {
		OpenAPI string         `json:"openapi"`
		Paths   map[string]any `json:"paths"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("document is not JSON: %v", err)
	}
	if !regexp.MustCompile(`^3\.\d+\.\d+$`).MatchString(doc.OpenAPI) {
		t.Fatalf("openapi = %q", doc.OpenAPI)
	}
	if strings.Contains(body, "shadow") {
		t.Fatal("the SPA shadowed the document")
	}

	head, headBody := request(t, http.MethodHead, ts.URL+openAPIPath)
	if head.StatusCode != http.StatusOK || headBody != "" || head.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("HEAD = %d %q %q", head.StatusCode, head.Header.Get("Content-Type"), headBody)
	}
}

func TestOpenAPIDocumentRejectsOtherMethods(t *testing.T) {
	ts := newSPATestServer(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		resp, _ := request(t, method, ts.URL+openAPIPath)
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s = %d, want 405", method, resp.StatusCode)
		}
	}
}

func TestNearbyPathsDoNotServeTheDocument(t *testing.T) {
	ts := newSPATestServer(t)
	for _, path := range []string{
		"/.well-known/openapi.json/", "/.well-known/openapi", "/.well-known/openapi.jsonx",
		"/api/.well-known/openapi.json", "/docs", "/redoc", "/openapi.json", "/api/openapi.json",
	} {
		resp, body := request(t, http.MethodGet, ts.URL+path)
		if resp.StatusCode == http.StatusOK && strings.Contains(body, `"openapi"`) {
			t.Errorf("GET %s served the document", path)
		}
	}
}

// Every registered API route is documented with its method, and the
// document describes nothing that is not registered.
func TestOpenAPIDocumentCoversEveryRoute(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(openAPIDocument, &doc); err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, route := range (&Server{}).routes() {
		method, path, _ := strings.Cut(route.pattern, " ")
		registered[strings.ToLower(method)+" "+path] = true
		if doc.Paths[path][strings.ToLower(method)] == nil {
			t.Errorf("route %s is not documented", route.pattern)
		}
	}
	for path, item := range doc.Paths {
		for method := range item {
			if !registered[method+" "+path] {
				t.Errorf("document describes unregistered %s %s", method, path)
			}
		}
	}
}
