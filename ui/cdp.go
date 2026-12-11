package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const cdpPrefix = "/devtools/"
const bidiPrefix = "/bidi/"
const cdpTicketParam = "nexus_cdp_ticket"

type cdpTicketIssuer func(sessionID, path string) (string, error)
type cdpTicketContextKey struct{}

type cdpTicket struct {
	loginToken string
	path       string
	expires    time.Time
}

func (g *loginGate) issueCDPTicket(loginToken, path string) string {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return ""
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for key, ticket := range g.cdpTickets {
		if !now.Before(ticket.expires) {
			delete(g.cdpTickets, key)
		}
	}
	if len(g.cdpTickets) >= 1024 {
		return ""
	}
	if g.cdpTickets == nil {
		g.cdpTickets = make(map[string]cdpTicket)
	}
	g.cdpTickets[token] = cdpTicket{loginToken, path, now.Add(90 * time.Second)}
	return token
}

func (g *loginGate) useCDPTicket(value, path string) (loginSession, bool) {
	if len(value) != 43 {
		return loginSession{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	ticket, ok := g.cdpTickets[value]
	if !ok || ticket.path != path || !time.Now().Before(ticket.expires) {
		return loginSession{}, false
	}
	delete(g.cdpTickets, value)
	session, ok := g.sessions[ticket.loginToken]
	if !ok {
		session, ok = g.automation[ticket.loginToken]
	}
	return session, ok && session.ctx.Err() == nil
}

func webdriverProxy(w http.ResponseWriter, r *http.Request) {
	proxy := reverseProxy(webdriverURI)
	if clean, ok := r.Context().Value(automationCleanupKey{}).(func(context.Context)); ok {
		proxy.ModifyResponse = func(response *http.Response) error {
			if response.StatusCode >= 200 && response.StatusCode < 300 || response.StatusCode == http.StatusNotFound {
				clean(r.Context())
			}
			return nil
		}
	}
	if r.Method == http.MethodPost && r.URL.Path == "/wd/hub/session" {
		origin := url.URL{Scheme: "ws", Host: r.Host}
		if r.TLS != nil {
			origin.Scheme = "wss"
		}
		if loginOrigin != "" {
			configured, err := url.Parse(loginOrigin)
			if err != nil {
				http.Error(w, "Invalid configured grid origin", http.StatusInternalServerError)
				return
			}
			origin = url.URL{Scheme: "wss", Host: configured.Host}
		}
		r.Header.Del("Accept-Encoding")
		issue, _ := r.Context().Value(cdpTicketContextKey{}).(cdpTicketIssuer)
		proxy.ModifyResponse = func(response *http.Response) error {
			return rewriteCDP(response, origin, issue)
		}
	}
	proxy.ServeHTTP(w, r)
}

func rewriteCDP(response *http.Response, origin url.URL, issue cdpTicketIssuer) error {
	if response.StatusCode != http.StatusOK {
		return nil
	}
	const maxResponse = 1 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	_ = response.Body.Close()
	if err != nil {
		return err
	}
	if len(data) > maxResponse {
		return errors.New("session response exceeded size limit")
	}
	var body map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&body) == nil {
		value, _ := body["value"].(map[string]any)
		sessionID, _ := value["sessionId"].(string)
		caps, _ := value["capabilities"].(map[string]any)
		address, _ := caps["se:cdp"].(string)
		endpoint, endpointErr := url.Parse(address)
		validEndpoint := endpointErr == nil && strings.HasPrefix(endpoint.Path, cdpPrefix)
		var ticket string
		if issue != nil && sessionID != "" {
			path := ""
			if validEndpoint && endpoint.Path == cdpPrefix+sessionID+"/" {
				path = endpoint.Path
			}
			ticket, err = issue(sessionID, path)
			if err != nil {
				return err
			}
		}
		changed := false
		if validEndpoint {
			origin.Path = endpoint.Path
			if ticket != "" {
				origin.RawQuery = url.Values{cdpTicketParam: {ticket}}.Encode()
			}
			caps["se:cdp"] = origin.String()
			changed = true
		}
		if address, ok := caps["webSocketUrl"].(string); ok && sessionID != "" {
			endpoint, parseErr := url.Parse(address)
			if parseErr == nil && endpoint.Path == bidiPrefix+sessionID+"/" {
				origin.Path, origin.RawQuery = endpoint.Path, ""
				caps["webSocketUrl"] = origin.String()
				changed = true
			}
		}
		if changed {
			data, err = json.Marshal(body)
			if err != nil {
				return err
			}
		}
	}
	response.Body = io.NopCloser(bytes.NewReader(data))
	response.ContentLength = int64(len(data))
	response.Header.Set("Content-Length", strconv.Itoa(len(data)))
	return nil
}
