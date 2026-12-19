package server

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// HostAllowlist restricts which Host headers the server answers, so a
// DNS-rebinding page (attacker.example resolving to this server's LAN
// address) cannot read the API from a victim's browser. IP-literal hosts
// and localhost are always allowed: they cannot be rebound, and the
// server is often reached by its private IP on a home network.
type HostAllowlist struct {
	any   bool
	names map[string]bool
}

// ParseAllowedHosts parses a comma-separated list of host names. "*"
// disables the check. Ports, case and a trailing dot are ignored. An
// empty list is an error: deployments must say which names they serve.
func ParseAllowedHosts(spec string) (*HostAllowlist, error) {
	h := &HostAllowlist{names: map[string]bool{}}
	for _, item := range strings.Split(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if item == "*" {
			h.any = true
			continue
		}
		name := normalizeHost(item)
		if name == "" || strings.ContainsAny(item, "/ *@") {
			return nil, fmt.Errorf("invalid allowed host %q", item)
		}
		h.names[name] = true
	}
	if !h.any && len(h.names) == 0 {
		return nil, fmt.Errorf("no allowed hosts configured")
	}
	return h, nil
}

func normalizeHost(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// Allows reports whether a request Host header is acceptable.
func (h *HostAllowlist) Allows(hostHeader string) bool {
	if h == nil || h.any {
		return true
	}
	host := normalizeHost(hostHeader)
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	return h.names[host]
}

// securityHeaders are set on every response. The UI never needs to be
// framed, so framing is refused outright (clickjacking on delete).
func securityHeaders(w http.ResponseWriter) {
	hdr := w.Header()
	hdr.Set("X-Frame-Options", "DENY")
	hdr.Set("Content-Security-Policy", "frame-ancestors 'none'")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Referrer-Policy", "same-origin")
}

// guard wraps the mux with the host allowlist and cross-origin (CSRF)
// protection. Browsers send Origin or Sec-Fetch-Site on cross-site POST
// and DELETE requests, which are refused; the DE1 tablet's uploader and
// curl send neither and keep working.
func (s *Server) guard(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.log.Warn("refused cross-origin request", "method", r.Method, "path", r.URL.Path,
			"origin", r.Header.Get("Origin"), "sec_fetch_site", r.Header.Get("Sec-Fetch-Site"))
		s.writeErr(w, http.StatusForbidden, "cross-origin request refused")
	}))
	protected := cop.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		securityHeaders(w)
		// Liveness stays reachable by any name (container health probes).
		if r.URL.Path != "/api/healthz" && !s.hosts.Allows(r.Host) {
			s.log.Warn("refused request for unknown host", "host", r.Host, "path", r.URL.Path)
			s.writeErr(w, http.StatusMisdirectedRequest, "unknown host")
			return
		}
		protected.ServeHTTP(w, r)
	})
}
