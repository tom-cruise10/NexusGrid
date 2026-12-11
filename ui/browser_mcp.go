package main

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
)

func (g *loginGate) browserMCP(w http.ResponseWriter, r *http.Request, scheme, secret string) {
	if len(r.Header.Values("Origin")) > 0 && !g.sameOrigin(r) {
		http.Error(w, "Request origin is not allowed", http.StatusForbidden)
		return
	}
	if !strings.EqualFold(scheme, "Bearer") {
		http.Error(w, "Automation token required", http.StatusUnauthorized)
		return
	}
	id, session, ok := g.authenticateAutomation(r.Context(), secret)
	if !ok {
		http.Error(w, "Invalid or expired automation token", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(session.ctx, cancel)
	defer stop()
	r = r.Clone(ctx)
	r.Header.Del("Cookie")
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Set("X-Nexus-Automation-ID", id)
	r.Header.Set("X-Nexus-Automation-Name", base64.RawURLEncoding.EncodeToString([]byte(session.user)))
	reverseProxy(browserMCPURI).ServeHTTP(w, r)
}
