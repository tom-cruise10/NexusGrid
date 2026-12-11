package main

import (
	"net/http"
	"net/url"
	"strings"
)

// Browser downloads can contain HTML or other active content. Serve them
// as attachments on the authenticated grid origin.
func artifactProxy(upstream *url.URL, w http.ResponseWriter, r *http.Request) {
	if !validArtifactPath(r.URL.Path, r.Method) {
		http.NotFound(w, r)
		return
	}
	proxy := reverseProxy(upstream)
	proxy.ModifyResponse = func(response *http.Response) error {
		if response.StatusCode >= 200 && response.StatusCode < 300 {
			response.Header.Set("Content-Disposition", "attachment")
			response.Header.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
		}
		return nil
	}
	proxy.ServeHTTP(w, r)
}

func validArtifactPath(path, method string) bool {
	read := method == http.MethodGet || method == http.MethodHead
	if !read && method != http.MethodDelete {
		return false
	}
	if rest, ok := strings.CutPrefix(path, "/download/"); ok {
		session, name, found := strings.Cut(rest, "/")
		return found && plainArtifactSegment(session) &&
			(plainArtifactSegment(name) || (read && name == ""))
	}
	rest, ok := strings.CutPrefix(path, "/logs/")
	return ok && (plainArtifactSegment(rest) || (read && rest == ""))
}

func plainArtifactSegment(name string) bool {
	return name != "" && name != "." && name != ".." &&
		!strings.ContainsAny(name, "/\\") &&
		strings.IndexFunc(name, func(r rune) bool { return r < ' ' || r == '\x7f' }) < 0
}
