package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aerokube/selenoid/session"
	ws "github.com/gorilla/websocket"
)

func TestMockBiDiRoutesToSessionDriver(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/session/bidi-fixture" {
			http.NotFound(w, r)
			return
		}
		upgrader := ws.Upgrader{}
		socket, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer socket.Close()
		_, _, err = socket.ReadMessage()
		if err != nil {
			return
		}
		_ = socket.WriteMessage(ws.TextMessage, []byte(`{"type":"event","method":"log.entryAdded","params":{"text":"mock console"}}`))
		_, _, _ = socket.ReadMessage()
	}))
	defer upstream.Close()
	driver, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf(`{"value":{"sessionId":"bidi-fixture","capabilities":{"webSocketUrl":"ws://driver.invalid:%s/session/bidi-fixture"}}}`, driver.Port())
	var target *url.URL
	body, id, err := processBodyWithBiDi([]byte(input), "grid.example.test", &target)
	if err != nil || id != "bidi-fixture" || target == nil || !strings.Contains(string(body), `"webSocketUrl":"ws://grid.example.test/bidi/bidi-fixture/"`) {
		t.Fatalf("unexpected mock BiDi response: %s (%v)", body, err)
	}
	streamContext, closeStream := context.WithCancel(context.Background())
	defer closeStream()
	entry := &session.Session{URL: driver, BiDiURL: target, StreamContext: streamContext, Timeout: time.Minute}
	sessions.Put(id, entry)
	defer func() {
		entry.Lock.Lock()
		sessions.Remove(id)
		stopIdleLocked(entry)
		entry.Lock.Unlock()
	}()
	public := httptest.NewServer(http.HandlerFunc(reverseProxy(nil, "BIDI")))
	defer public.Close()
	dialer := ws.Dialer{HandshakeTimeout: 2 * time.Second}
	socket, _, err := dialer.Dial("ws"+strings.TrimPrefix(public.URL, "http")+"/bidi/"+id+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	if err := socket.WriteMessage(ws.TextMessage, []byte(`{"id":1,"method":"session.subscribe","params":{"events":["log.entryAdded"]}}`)); err != nil {
		t.Fatal(err)
	}
	_ = socket.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, message, err := socket.ReadMessage()
	if err != nil || !strings.Contains(string(message), "log.entryAdded") {
		t.Fatalf("BiDi event missing: %s (%v)", message, err)
	}
	closeStream()
	_, _, err = socket.ReadMessage()
	if err == nil {
		t.Fatal("BiDi stream did not close")
	}
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("BiDi stream remained open until the read deadline")
	}
}
