package main

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCDPTicketScopeAndLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gate := &loginGate{sessions: map[string]loginSession{"login": {ctx: ctx, cancel: cancel}}}
	path := cdpPrefix + "session-one/"
	ticket := gate.issueCDPTicket("login", path)
	if _, ok := gate.useCDPTicket(ticket, cdpPrefix+"session-two/"); ok {
		t.Fatal("ticket accepted for a different browser session")
	}
	if _, ok := gate.useCDPTicket(ticket, path); !ok {
		t.Fatal("valid ticket rejected")
	}
	if _, ok := gate.useCDPTicket(ticket, path); ok {
		t.Fatal("ticket accepted twice")
	}
	expired := gate.issueCDPTicket("login", path)
	entry := gate.cdpTickets[expired]
	entry.expires = time.Now().Add(-time.Second)
	gate.cdpTickets[expired] = entry
	if _, ok := gate.useCDPTicket(expired, path); ok {
		t.Fatal("expired ticket accepted")
	}
	revoked := gate.issueCDPTicket("login", path)
	gate.revoke("login")
	if _, ok := gate.useCDPTicket(revoked, path); ok {
		t.Fatal("ticket accepted after logout")
	}
}

func TestRewriteCDPUsesPublicOrigin(t *testing.T) {
	response := &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"value":{"sessionId":"123","capabilities":{"se:cdp":"ws://grid:4444/devtools/123/","browserVersion":"159.0","large":9007199254740993}}}`)),
	}
	if err := rewriteCDP(response, url.URL{Scheme: "wss", Host: "staging.example.test"}, nil); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"se:cdp":"wss://staging.example.test/devtools/123/"`) ||
		!strings.Contains(string(body), "9007199254740993") || int64(len(body)) != response.ContentLength {
		t.Fatalf("incorrect rewritten response: %s", body)
	}
}
