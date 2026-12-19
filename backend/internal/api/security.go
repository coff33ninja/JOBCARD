package api

import (
	"crypto/subtle"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"jobcard/internal/core"
)

// secure protects a loopback listener against DNS rebinding and cross-site requests.
// TrustedHosts is an exact hostname allowlist for a reverse proxy that forwards the
// original Host and Origin. It does not trust forwarded headers or arbitrary hosts.
func (s *Server) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Loopback && !isLoopbackHost(r.Host) && !isTrustedHost(r.Host, s.TrustedHosts) {
			writeErr(w, &core.AppError{Status: 403, Code: "FORBIDDEN_HOST", Message: "Host not allowed"})
			return
		}
		if o := r.Header.Get("Origin"); o != "" && !originAllowedForHost(o, r.Host, s.TrustedHosts) {
			writeErr(w, &core.AppError{Status: 403, Code: "FORBIDDEN_ORIGIN", Message: "Cross-site requests are not allowed"})
			return
		}
		if s.Token != "" && strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodOptions {
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if got == r.Header.Get("Authorization") || subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="jobcard"`)
				writeErr(w, &core.AppError{Status: 401, Code: "UNAUTHORIZED", Message: "A valid bearer token is required"})
				return
			}
		}
		if (r.Method == http.MethodPost || r.Method == http.MethodPut) && r.ContentLength != 0 {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			multipartUpload := false
			if r.Method == http.MethodPost && mt == "multipart/form-data" {
				path := r.URL.Path
				multipartUpload = strings.HasPrefix(path, "/api/v1/contracts/") && strings.HasSuffix(path, "/documents") ||
					strings.HasPrefix(path, "/api/v1/payments/") && strings.HasSuffix(path, "/proofs") ||
					strings.HasPrefix(path, "/api/v1/stock/supplier-invoices/") && strings.HasSuffix(path, "/documents") ||
					strings.HasPrefix(path, "/api/v1/stock/supplier-invoices/") && strings.HasSuffix(path, "/proofs") ||
					strings.HasPrefix(path, "/api/v1/stock/return-dispatches/") && strings.HasSuffix(path, "/proofs") ||
					path == "/api/v1/data/import"
			}
			if err != nil || (mt != "application/json" && !multipartUpload) {
				writeErr(w, &core.AppError{Status: 415, Code: "UNSUPPORTED_MEDIA_TYPE", Message: "Request bodies must be application/json or a supported multipart upload"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func hostname(hostport string) string {
	h, _, err := net.SplitHostPort(hostport)
	if err != nil {
		h = hostport
	}
	return strings.Trim(strings.ToLower(h), "[]")
}

func isLoopbackName(h string) bool {
	return strings.EqualFold(h, "localhost") || h == "127.0.0.1" || h == "::1"
}

func isLoopbackHost(hostport string) bool { return isLoopbackName(hostname(hostport)) }

func isTrustedHost(hostport string, trusted []string) bool {
	h := hostname(hostport)
	for _, allowed := range trusted {
		if h == strings.TrimSuffix(strings.ToLower(strings.TrimSpace(allowed)), ".") {
			return true
		}
	}
	return false
}

func originAllowed(origin, host string) bool {
	return originAllowedForHost(origin, host, nil)
}

func originAllowedForHost(origin, host string, trusted []string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if isLoopbackName(u.Hostname()) || u.Host == host {
		return true
	}
	return isTrustedHost(u.Host, trusted) && isTrustedHost(host, trusted) && hostname(u.Host) == hostname(host)
}

// IsLoopbackAddr reports whether a listen address (host:port) is bound to loopback only.
func IsLoopbackAddr(addr string) bool {
	return isLoopbackName(hostname(addr))
}
