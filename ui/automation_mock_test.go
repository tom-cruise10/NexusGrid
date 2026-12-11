package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestMockAutomationWorkflow(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.Query().Has(cdpTicketParam) {
			t.Error("gateway forwarded a credential to WebDriver")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/vnc-view/fixture/":
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.URL.RawQuery != "" {
				t.Error("view ticket reached core")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/internal/grid/containers":
			_, _ = io.WriteString(w, `[{"name":"mock-browser","kind":"browser","sessionId":"fixture"}]`)
		case "/wd/hub/session":
			if !strings.HasSuffix(r.Header.Get("X-Nexus-Client-Quota"), ":2") {
				t.Error("client quota was not forwarded")
			}
			_, _ = io.WriteString(w, `{"value":{"sessionId":"fixture","capabilities":{"se:cdp":"ws://mock-grid/devtools/fixture/","webSocketUrl":"ws://mock-grid/bidi/fixture/"}}}`)
		case "/wd/hub/session/fixture/title":
			_, _ = io.WriteString(w, `{"value":"Offline fixture"}`)
		case "/devtools/fixture/", "/bidi/fixture/":
			upgrader := websocket.Upgrader{}
			socket, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				t.Errorf("mock CDP upgrade: %v", err)
				return
			}
			defer socket.Close()
			for {
				var command struct {
					ID int `json:"id"`
				}
				if socket.ReadJSON(&command) != nil {
					return
				}
				if socket.WriteJSON(map[string]any{"id": command.ID, "result": map[string]string{"product": "Mock Chrome"}}) != nil {
					return
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	oldDriver, oldStatus, oldOrigin, oldMCP := webdriverURI, statusURI, loginOrigin, browserMCPURI
	t.Cleanup(func() { webdriverURI, statusURI, loginOrigin, browserMCPURI = oldDriver, oldStatus, oldOrigin, oldMCP })
	var err error
	webdriverURI, err = url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	statusURI = webdriverURI

	const password = "mock-admin-password"
	dir := t.TempDir()
	passwordPath := filepath.Join(dir, "password")
	if err := os.WriteFile(passwordPath, []byte(password), 0600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "accounts.db")
	gate, err := newLoginGate("https://grid.example.test", "", dbPath, "admin", passwordPath, "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.db.Close()
	m := http.NewServeMux()
	m.HandleFunc("/wd/hub/", webdriverProxy)
	m.HandleFunc(cdpPrefix, reverseProxy(webdriverURI).ServeHTTP)
	m.HandleFunc(bidiPrefix, reverseProxy(webdriverURI).ServeHTTP)
	gateway := httptest.NewTLSServer(gate.wrap(m))
	defer gateway.Close()
	gate.origin, loginOrigin = gateway.URL, gateway.URL
	client := gateway.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	var admin *http.Cookie
	request := func(method, path, body, auth string, status int) *http.Response {
		t.Helper()
		r, err := http.NewRequest(method, gateway.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		switch auth {
		case "login":
			r.Header.Set("Origin", gateway.URL)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		case "admin":
			r.Header.Set("Origin", gateway.URL)
			r.AddCookie(admin)
		case "":
		default:
			r.Header.Set("Authorization", "Bearer "+auth)
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { response.Body.Close() })
		if response.StatusCode != status {
			t.Fatalf("%s %s returned %d, want %d", method, path, response.StatusCode, status)
		}
		return response
	}
	login := request("POST", "/login", url.Values{"username": {"admin"}, "password": {password}}.Encode(), "login", 303)
	if cookies := login.Cookies(); len(cookies) == 1 {
		admin = cookies[0]
	} else {
		t.Fatal("mock login did not issue a cookie")
	}
	_ = login.Body.Close()

	const route = "/admin/automation-tokens"
	create := func(body string) (automationToken, string) {
		t.Helper()
		var result struct {
			automationToken
			Secret string
		}
		r := request("POST", route, body, "admin", 201)
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		if result.ID == "" || result.Secret == "" {
			t.Fatal("token creation returned incomplete data")
		}
		return result.automationToken, result.Secret
	}
	permanent, secret := create(`{"name":"n8n","neverExpires":true}`)
	timed, other := create(`{"name":"Studio","days":1}`)
	if permanent.Expires != 0 || timed.Expires <= time.Now().Unix() {
		t.Fatal("incorrect automation token expiry")
	}
	mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" || r.Header.Get("Authorization") != "Bearer "+secret ||
			r.Header.Get("X-Nexus-Automation-ID") != permanent.ID || r.Header.Get("X-Nexus-Automation-Name") != "bjhu" ||
			r.Header.Get("Cookie") != "" {
			t.Error("MCP gateway did not receive the verified automation identity")
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer mcp.Close()
	browserMCPURI, err = url.Parse(mcp.URL)
	if err != nil {
		t.Fatal(err)
	}
	request("POST", "/mcp", "{}", "admin", 401)
	request("POST", "/mcp", "{}", secret, 202)
	list, err := io.ReadAll(request("GET", route, "", "admin", 200).Body)
	if err != nil || strings.Contains(string(list), secret) || strings.Contains(string(list), other) {
		t.Fatal("could not safely list token metadata")
	}
	request("POST", route+"/"+permanent.ID+"/quota", `{"limit":2}`, "admin", 204)
	request("POST", route+"/"+permanent.ID+"/quota", `{"limit":3}`, other, 403)
	request("GET", route, "", secret, 403)
	request("POST", viewAdminPrefix+"fixture", "", secret, 403)
	view := request("POST", viewAdminPrefix+"fixture", "", "admin", 200)
	var share struct {
		URL       string
		ExpiresAt int64
	}
	if err := json.NewDecoder(view.Body).Decode(&share); err != nil {
		t.Fatal(err)
	}
	ticket := strings.TrimPrefix(share.URL, gateway.URL+"/#/view/fixture/")
	if len(ticket) != 43 {
		t.Fatal("invalid mock VNC view URL")
	}
	verifyView := func(cookie bool, id string, expected int) {
		t.Helper()
		r, err := http.NewRequest("GET", gateway.URL+viewSocketPrefix+id+"?view="+ticket, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Origin", gateway.URL)
		r.Header.Set("Upgrade", "websocket")
		if cookie {
			r.AddCookie(admin)
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != expected {
			t.Fatalf("view request returned %d, want %d", response.StatusCode, expected)
		}
	}
	verifyView(false, "fixture", 401)
	verifyView(true, "other", 403)
	verifyView(true, "fixture", 204)
	gate.mu.Lock()
	gate.vncViews[ticket] = vncViewLink{"fixture", time.Now().Add(-time.Second)}
	gate.mu.Unlock()
	verifyView(true, "fixture", 403)

	request("GET", "/status", "", "", 401)
	const inventory = "/admin/grid/containers"
	request("GET", inventory, "", "", 401)
	request("GET", inventory, "", secret, 403)
	inventoryResponse := request("GET", inventory, "", "admin", 200)
	var containers struct {
		Configured bool
		Containers []struct{ Name string }
	}
	if err := json.NewDecoder(inventoryResponse.Body).Decode(&containers); err != nil ||
		!containers.Configured || len(containers.Containers) != 1 || containers.Containers[0].Name != "mock-browser" {
		t.Fatal("authorized admin did not receive the mock inventory")
	}
	request("POST", webdriverSessionPath, `{"capabilities":{"firstMatch":[{"selenoid:options":{"additionalNetworks":["mock"]}}]}}`, secret, 403)
	response := request("POST", webdriverSessionPath, `{"capabilities":{"alwaysMatch":{"browserName":"chrome"}}}`, secret, 200)
	var created struct {
		Value struct {
			Capabilities map[string]string
		}
	}
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	request("GET", webdriverSessionPath+"/fixture/title", "", secret, 200)
	request("GET", webdriverSessionPath+"/fixture/title", "", other, 403)
	request("POST", viewAutomationPrefix+"fixture", "", other, 403)
	ownView := request("POST", viewAutomationPrefix+"fixture", "", secret, 200)
	if err := json.NewDecoder(ownView.Body).Decode(&share); err != nil || share.ExpiresAt <= time.Now().Unix() {
		t.Fatal("owning token did not receive an expiring view link")
	}
	request("DELETE", webdriverSessionPath+"/fixture", "", other, 403)

	dialer := websocket.Dialer{
		TLSClientConfig:  client.Transport.(*http.Transport).TLSClientConfig,
		HandshakeTimeout: 2 * time.Second,
	}
	bidiEndpoint := created.Value.Capabilities["webSocketUrl"]
	if bidiEndpoint != "wss"+strings.TrimPrefix(gateway.URL, "https")+"/bidi/fixture/" {
		t.Fatal("BiDi URL was not rewritten")
	}
	if denied, response, err := dialer.Dial(bidiEndpoint, http.Header{"Authorization": {"Bearer " + other}}); err == nil {
		denied.Close()
		t.Fatal("another token received access to the BiDi socket")
	} else if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatal("wrong token was not denied")
	} else {
		response.Body.Close()
	}
	bidiSocket, _, err := dialer.Dial(bidiEndpoint, http.Header{"Authorization": {"Bearer " + secret}})
	if err != nil {
		t.Fatal("owning token could not open the BiDi socket")
	}
	defer bidiSocket.Close()
	endpoint := created.Value.Capabilities["se:cdp"]
	socket, _, err := dialer.Dial(endpoint, nil)
	if err != nil {
		t.Fatal("URL-only CDP connection failed")
	}
	defer socket.Close()
	if err := socket.WriteJSON(map[string]any{"id": 1, "method": "Browser.getVersion"}); err != nil {
		t.Fatal(err)
	}
	_, message, err := socket.ReadMessage()
	if err != nil || !strings.Contains(string(message), "Mock Chrome") {
		t.Fatal("mock CDP command did not receive a response")
	}
	if replay, resp, err := dialer.Dial(endpoint, nil); err == nil {
		replay.Close()
		t.Fatal("CDP ticket was accepted twice")
	} else if resp == nil || resp.StatusCode != 401 {
		t.Fatal("replayed CDP ticket did not return 401")
	} else {
		resp.Body.Close()
	}
	request("DELETE", route+"/"+permanent.ID, "", "admin", 204)
	request("GET", webdriverSessionPath+"/fixture/title", "", secret, 401)
	if err := socket.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := socket.ReadMessage(); err == nil {
		t.Fatal("revoked token's CDP connection stayed open")
	} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("revocation did not close the CDP connection before the deadline")
	}
}
