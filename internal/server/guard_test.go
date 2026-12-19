package server

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlos-sarmiento/decentview/internal/store"
)

func newGuardedServer(t *testing.T, hosts string) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	allow, err := ParseAllowedHosts(hosts)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, allow))
	t.Cleanup(ts.Close)
	return ts
}

func do(t *testing.T, method, url, host string, hdr map[string]string, body []byte) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestParseAllowedHosts(t *testing.T) {
	if _, err := ParseAllowedHosts(""); err == nil {
		t.Error("empty list must be rejected")
	}
	if _, err := ParseAllowedHosts(" , "); err == nil {
		t.Error("blank entries only must be rejected")
	}
	if _, err := ParseAllowedHosts("https://x.example/"); err == nil {
		t.Error("URLs must be rejected")
	}
	h, err := ParseAllowedHosts("Decent.Example., other.example:8443")
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{
		"decent.example":      true,
		"DECENT.example:443":  true,
		"other.example":       true,
		"evil.example":        false,
		"decent.example.evil": false,
		"":                    false,
		"192.168.1.20:8080":   true,
		"10.0.0.5":            true,
		"[fd00::1]:8080":      true,
		"localhost:8080":      true,
		"app.localhost":       true,
	} {
		if got := h.Allows(host); got != want {
			t.Errorf("Allows(%q) = %v, want %v", host, got, want)
		}
	}
	any, err := ParseAllowedHosts("*")
	if err != nil || !any.Allows("anything.example") {
		t.Errorf("* must allow any host: %v", err)
	}
}

func TestHostAllowlistBlocksRebinding(t *testing.T) {
	ts := newGuardedServer(t, "decent.example")
	if resp, _ := do(t, "GET", ts.URL+"/api/shots", "attacker.example", nil, nil); resp.StatusCode != http.StatusMisdirectedRequest {
		t.Errorf("rebinding host = %d, want 421", resp.StatusCode)
	}
	if resp, _ := do(t, "GET", ts.URL+"/api/shots", "decent.example", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("allowed host = %d, want 200", resp.StatusCode)
	}
	// httptest serves on 127.0.0.1: IP-literal Host is always allowed.
	if resp, _ := do(t, "GET", ts.URL+"/api/shots", "", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("IP host = %d, want 200", resp.StatusCode)
	}
	if resp, _ := do(t, "GET", ts.URL+"/api/healthz", "anything.example", nil, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("healthz under any host = %d, want 200", resp.StatusCode)
	}
}

func TestCrossOriginWritesRefused(t *testing.T) {
	ts := newGuardedServer(t, "decent.example")
	shot := sampleShot(t, "20210921T085910.shot")
	cases := []struct {
		name string
		hdr  map[string]string
		want int
	}{
		{"cross-site fetch", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, http.StatusForbidden},
		{"cross-origin without fetch metadata", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"same-origin browser", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://decent.example"}, http.StatusOK},
		{"non-browser client (DE1 tablet, curl)", nil, http.StatusOK},
	}
	for _, c := range cases {
		resp, body := do(t, "POST", ts.URL+"/api/shots/upload", "decent.example", c.hdr, shot)
		if resp.StatusCode != c.want {
			t.Errorf("%s: upload = %d %s, want %d", c.name, resp.StatusCode, body, c.want)
		}
	}
	resp, _ := do(t, "DELETE", ts.URL+"/api/shots/1", "decent.example", map[string]string{"Sec-Fetch-Site": "cross-site"}, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site delete = %d, want 403", resp.StatusCode)
	}
	resp, _ = do(t, "DELETE", ts.URL+"/api/shots", "decent.example", map[string]string{"Origin": "https://evil.example"}, []byte(`{"ids":[1]}`))
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin bulk delete = %d, want 403", resp.StatusCode)
	}
	// Reads stay available cross-site (the data is not secret on the LAN,
	// and the Host check is what stops rebinding reads).
	resp, _ = do(t, "GET", ts.URL+"/api/shots/1", "decent.example", map[string]string{"Sec-Fetch-Site": "cross-site"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("cross-site GET = %d, want 200", resp.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts := newGuardedServer(t, "decent.example")
	for _, path := range []string{"/api/shots", "/api/missing"} {
		resp, _ := do(t, "GET", ts.URL+path, "decent.example", nil, nil)
		for k, want := range map[string]string{
			"X-Frame-Options":         "DENY",
			"Content-Security-Policy": "frame-ancestors 'none'",
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "same-origin",
		} {
			if got := resp.Header.Get(k); got != want {
				t.Errorf("%s %s = %q, want %q", path, k, got, want)
			}
		}
	}
}

func TestUploadErrorsAreGeneric(t *testing.T) {
	ts := newGuardedServer(t, "*")
	resp, body := do(t, "POST", ts.URL+"/api/shots/upload", "", nil, []byte(`{"elapsed": [1, "secret-detail"`))
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if strings.Contains(body, "invalid") || strings.Contains(body, "secret-detail") || !strings.Contains(body, errNotAShot) {
		t.Errorf("parse error leaked detail: %s", body)
	}

	big := bytes.Repeat([]byte("x"), maxUpload+1)
	resp, body = do(t, "POST", ts.URL+"/api/shots/upload", "", nil, big)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized raw body = %d %s, want 413", resp.StatusCode, body)
	}
}
