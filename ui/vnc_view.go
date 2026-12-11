package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const viewAdminPrefix = "/admin/vnc-view/"
const viewAutomationPrefix = "/automation/vnc-view/"
const viewSocketPrefix = "/ws/vnc-view/"

type vncViewLink struct {
	sessionID string
	expires   time.Time
}

func (g *loginGate) createVNCView(w http.ResponseWriter, r *http.Request, id string) {
	if !webdriverSessionID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	target := statusURI.ResolveReference(&url.URL{Path: "/vnc-view/" + id + "/"})
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target.String(), nil)
	if err != nil {
		adminFailure(w, err)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		adminFailure(w, err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		http.Error(w, "Live VNC is unavailable for this session", http.StatusNotFound)
		return
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		adminFailure(w, err)
		return
	}
	ticket := base64.RawURLEncoding.EncodeToString(random[:])
	now := time.Now()
	g.mu.Lock()
	for key, link := range g.vncViews {
		if !now.Before(link.expires) {
			delete(g.vncViews, key)
		}
	}
	if len(g.vncViews) >= 256 {
		g.mu.Unlock()
		http.Error(w, "View link capacity reached", http.StatusTooManyRequests)
		return
	}
	if g.vncViews == nil {
		g.vncViews = make(map[string]vncViewLink)
	}
	link := vncViewLink{id, now.Add(5 * time.Minute)}
	g.vncViews[ticket] = link
	g.mu.Unlock()
	adminJSON(w, map[string]any{"url": g.origin + "/#/view/" + id + "/" + ticket, "expiresAt": link.expires.Unix()})
}

func (g *loginGate) serveVNCView(w http.ResponseWriter, r *http.Request, viewer loginSession) {
	id := strings.TrimPrefix(r.URL.Path, viewSocketPrefix)
	if !webdriverSessionID.MatchString(id) || r.Method != http.MethodGet || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.NotFound(w, r)
		return
	}
	ticket := r.URL.Query().Get("view")
	g.mu.Lock()
	link, ok := g.vncViews[ticket]
	g.mu.Unlock()
	if !ok || id != link.sessionID || !time.Now().Before(link.expires) {
		http.Error(w, "View link is invalid or expired", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithDeadline(r.Context(), link.expires)
	defer cancel()
	r = r.Clone(ctx)
	r.URL.RawQuery = ""
	r.URL.RawPath = ""
	r.URL.Path = "/vnc-view/" + id + "/"
	g.serveSession(w, r, reverseProxy(statusURI), viewer, nil)
}
