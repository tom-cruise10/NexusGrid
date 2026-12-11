package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	loginCookie = "__Host-nexus_session"
	loginTTL    = 8 * time.Hour
	loginWindow = time.Minute
)

type loginSession struct {
	user   string
	role   string
	ctx    context.Context
	cancel context.CancelFunc
}

type requestRate struct {
	window   time.Time
	attempts int
}

func (r *requestRate) take(limit int) (bool, int) {
	now := time.Now()
	if now.Sub(r.window) >= loginWindow {
		r.window, r.attempts = now, 0
	}
	allowed := r.attempts < limit
	if allowed {
		r.attempts++
	}
	return allowed, int(time.Until(r.window.Add(loginWindow)).Seconds()) + 1
}

type loginGate struct {
	origin        string
	users         map[string][]byte
	db            *sql.DB
	dummy         []byte
	signupEnabled bool
	catalog       *browserCatalog
	limitPath     string

	mu         sync.Mutex
	sessions   map[string]loginSession
	automation map[string]loginSession
	cdpTickets map[string]cdpTicket
	vncViews   map[string]vncViewLink
	loginRate  requestRate
	signupRate requestRate
}

func newLoginGate(origin, file, dbPath, admin, passwordFile, browserConfig string, signup bool) (*loginGate, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || origin != "https://"+u.Host {
		return nil, errors.New("login origin must be an exact HTTPS origin, without a trailing slash")
	}
	gate := &loginGate{origin: origin, sessions: make(map[string]loginSession)}
	if file != "" {
		gate.users, err = readLoginUsers(file)
		if err != nil {
			return nil, err
		}
	}
	if dbPath != "" {
		gate.db, gate.dummy, err = openAccounts(dbPath, admin, passwordFile, gate.users)
		if err != nil {
			return nil, err
		}
		gate.users = nil
		gate.signupEnabled = signup
		if browserConfig != "" {
			gate.catalog = &browserCatalog{path: browserConfig}
		}
		return gate, nil
	}
	if len(gate.users) == 0 || signup || browserConfig != "" || passwordFile != "" {
		return nil, errors.New("configure a users file or an accounts database; signup and admin controls require SQLite")
	}
	for _, hash := range gate.users {
		gate.dummy = hash
		break
	}
	return gate, nil
}

func readLoginUsers(file string) (map[string][]byte, error) {
	data, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	users := make(map[string][]byte)
	scanner := bufio.NewScanner(data)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		name, hash, ok := strings.Cut(line, ":")
		cost, hashErr := bcrypt.Cost([]byte(hash))
		if !ok || name == "" || users[name] != nil || hashErr != nil || cost < 10 || cost > 12 {
			return nil, errors.New("login users file requires unique usernames and bcrypt hashes with cost 10–12")
		}
		users[name] = []byte(hash)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, errors.New("login users file contains no accounts")
	}
	return users, nil
}

func (g *loginGate) sameOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	return len(origins) == 1 && origins[0] == g.origin
}

func (g *loginGate) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'")
		r.Header.Del("X-Nexus-Client-Quota")
		readOnly := r.Method == http.MethodGet || r.Method == http.MethodHead
		isSocket := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
		scheme, secret, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if r.URL.Path == "/mcp" && browserMCPURI != nil {
			g.browserMCP(w, r, scheme, secret)
			return
		}
		if strings.EqualFold(scheme, "Bearer") {
			if len(r.Header.Values("Origin")) > 0 && !g.sameOrigin(r) {
				http.Error(w, "Request origin is not allowed", http.StatusForbidden)
				return
			}
			g.automationRequest(w, r, next, secret)
			return
		}
		// Native CDP clients omit Origin. Browser handshakes still require the
		// configured origin, and both paths require an authenticated session.
		originRequired := !readOnly || len(r.Header.Values("Origin")) > 0 ||
			(isSocket && !strings.HasPrefix(r.URL.Path, cdpPrefix) && !strings.HasPrefix(r.URL.Path, bidiPrefix))
		if originRequired && !g.sameOrigin(r) {
			http.Error(w, "Request origin is not allowed", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/ping":
			if readOnly {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		case "/nexus-grid.svg":
			if readOnly {
				next.ServeHTTP(w, r)
				return
			}
		case "/login":
			g.login(w, r)
			return
		case "/signup":
			g.signup(w, r)
			return
		}

		token, session, ok := g.session(r)
		if r.Method == http.MethodGet && isSocket && strings.HasPrefix(r.URL.Path, cdpPrefix) {
			query := r.URL.Query()
			if query.Has(cdpTicketParam) {
				if !ok {
					session, ok = g.useCDPTicket(query.Get(cdpTicketParam), r.URL.Path)
				}
				query.Del(cdpTicketParam)
				r.URL.RawQuery = query.Encode()
			}
		}
		if !ok {
			if readOnly && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			http.Error(w, "Sign in required", http.StatusUnauthorized)
			return
		}

		if strings.HasPrefix(r.URL.Path, viewSocketPrefix) {
			g.serveVNCView(w, r, session)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/admin/") {
			g.admin(w, r, token)
			return
		}

		switch r.URL.Path {
		case "/auth/session":
			if !readOnly {
				w.Header().Set("Allow", "GET, HEAD")
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"user": session.user, "role": session.role})
			return
		case "/logout":
			if r.Method != http.MethodPost {
				w.Header().Set("Allow", "POST")
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			g.revoke(token)
			http.SetCookie(w, sessionCookie("", -1))
			log.Printf("[AUTH] sign-out user=%q", session.user)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		var issue cdpTicketIssuer
		if r.Method == http.MethodPost && r.URL.Path == webdriverSessionPath {
			issue = func(_, path string) (string, error) {
				if path == "" {
					return "", nil
				}
				return g.issueCDPTicket(token, path), nil
			}
		}
		g.serveSession(w, r, next, session, issue)
	})
}

func (g *loginGate) serveSession(w http.ResponseWriter, r *http.Request, next http.Handler, session loginSession, issue cdpTicketIssuer) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(session.ctx, cancel)
	defer stop()
	if session.ctx.Err() != nil {
		http.Error(w, "Session expired", http.StatusUnauthorized)
		return
	}
	if issue != nil {
		ctx = context.WithValue(ctx, cdpTicketContextKey{}, issue)
	}
	r = r.Clone(ctx)
	r.Header.Del("Cookie")
	r.Header.Del("Authorization")
	next.ServeHTTP(&sessionWriter{ResponseWriter: w, ctx: ctx}, r)
}

func (g *loginGate) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if _, _, ok := g.session(r); ok {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		g.renderLogin(w, http.StatusOK, "")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		g.renderLogin(w, http.StatusBadRequest, "The sign-in request was invalid.")
		return
	}
	g.mu.Lock()
	allowed, retry := g.loginRate.take(24)
	g.mu.Unlock()
	if !allowed {
		w.Header().Set("Retry-After", fmt.Sprint(retry))
		g.renderLogin(w, http.StatusTooManyRequests, "Too many attempts. Try again shortly.")
		return
	}
	user, password := r.PostForm.Get("username"), r.PostForm.Get("password")
	item, lookupErr := g.account(r.Context(), user)
	hash := g.dummy
	if lookupErr == nil {
		hash = item.hash
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || lookupErr != nil || item.Status != accountActive {
		log.Print("[AUTH] sign-in rejected")
		g.renderLogin(w, http.StatusUnauthorized, "The username or password is incorrect.")
		return
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		http.Error(w, "Sign-in unavailable", http.StatusServiceUnavailable)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	if previous, _, ok := g.session(r); ok {
		g.revoke(previous)
	}
	g.mu.Lock()
	current, err := g.account(r.Context(), user)
	if err != nil || current.Status != accountActive || !bytes.Equal(current.hash, hash) {
		g.mu.Unlock()
		g.renderLogin(w, http.StatusUnauthorized, "The username or password is incorrect.")
		return
	}
	for key, session := range g.sessions {
		if session.ctx.Err() != nil {
			delete(g.sessions, key)
		}
	}
	if len(g.sessions) >= 256 {
		g.mu.Unlock()
		http.Error(w, "Sign-in temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginTTL)
	g.sessions[token] = loginSession{user: user, role: current.Role, ctx: ctx, cancel: cancel}
	g.mu.Unlock()
	http.SetCookie(w, sessionCookie(token, int(loginTTL.Seconds())))
	log.Printf("[AUTH] sign-in user=%q", user)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (g *loginGate) session(r *http.Request) (string, loginSession, bool) {
	cookie, err := r.Cookie(loginCookie)
	if err != nil || len(cookie.Value) != 43 {
		return "", loginSession{}, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	session, ok := g.sessions[cookie.Value]
	return cookie.Value, session, ok && session.ctx.Err() == nil
}

func (g *loginGate) revoke(token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if session, ok := g.sessions[token]; ok {
		session.cancel()
		delete(g.sessions, token)
	}
}

func sessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: loginCookie, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
}

type sessionWriter struct {
	http.ResponseWriter
	ctx      context.Context
	prepared bool
}

func (w *sessionWriter) prepareHeaders() {
	if w.prepared {
		return
	}
	w.prepared = true
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Del("Access-Control-Allow-Origin")
}

func (w *sessionWriter) WriteHeader(status int) {
	w.prepareHeaders()
	w.ResponseWriter.WriteHeader(status)
}

func (w *sessionWriter) Write(data []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	w.prepareHeaders()
	return w.ResponseWriter.Write(data)
}

func (w *sessionWriter) Flush() {
	if w.ctx.Err() == nil {
		w.prepareHeaders()
		_ = http.NewResponseController(w.ResponseWriter).Flush()
	}
}

func (w *sessionWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		go func() {
			<-w.ctx.Done()
			_ = conn.Close()
		}()
	}
	return conn, rw, err
}

func (g *loginGate) renderLogin(w http.ResponseWriter, code int, message string) {
	renderAccountPage(w, code, false, g.signupEnabled, message)
}

func renderAccountPage(w http.ResponseWriter, code int, signup, signupEnabled bool, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	w.WriteHeader(code)
	_ = loginPage.Execute(w, struct {
		Signup, ShowSignup bool
		Message            string
	}{signup, signupEnabled, message})
}

var loginPage = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{if .Signup}}Request access{{else}}Sign in{{end}} · Nexus Grid</title><link rel="icon" href="/nexus-grid.svg">
<style>
*{box-sizing:border-box} body{margin:0;min-height:100vh;display:grid;place-items:center;padding:20px;background:#0c111c;color:#edf3ff;font:15px/1.5 system-ui,sans-serif;color-scheme:dark}
main{width:min(100%,400px);background:#121a2a;border:1px solid #35435b;border-radius:14px;padding:clamp(20px,7vw,34px)}
.brand{display:flex;align-items:center;gap:12px;margin-bottom:24px}.brand img{width:44px;height:44px;border-radius:9px}.brand small{display:block;color:#a8b6cc}
h1{font-size:27px;margin:0 0 18px}label{display:block;margin:13px 0 5px}input,button{width:100%;min-height:44px;font:inherit;border-radius:7px;padding:8px 11px}
input{background:#0f1624;color:#edf3ff;border:1px solid #566781}button{margin-top:20px;border:0;background:#62e5ef;color:#0b1923;font-weight:700;cursor:pointer}
:focus-visible{outline:2px solid #62e5ef;outline-offset:3px}.error{color:#ffb3bc;margin:0 0 12px}.note{color:#a8b6cc}a{color:#62e5ef}
</style></head><body><main>
<div class="brand"><img src="/nexus-grid.svg" alt=""><div><strong>Nexus Grid</strong><small>Browser Automation Engine</small></div></div>
<h1>{{if .Signup}}Request access{{else}}Sign in{{end}}</h1>{{if .Message}}<p class="{{if .Signup}}note{{else}}error{{end}}" role="status">{{.Message}}</p>{{end}}
<form method="post" action="{{if .Signup}}/signup{{else}}/login{{end}}">
<label for="username">Username</label><input id="username" name="username" autocomplete="username" required maxlength="128">
<label for="password">Password</label><input id="password" name="password" type="password" autocomplete="{{if .Signup}}new-password{{else}}current-password{{end}}" required maxlength="72">
<button type="submit">{{if .Signup}}Request access{{else}}Sign in{{end}}</button>
</form>{{if .Signup}}<p class="note">An administrator must approve your account. <a href="/login">Back to sign in</a></p>{{else if .ShowSignup}}<p class="note"><a href="/signup">Request an account</a></p>{{end}}</main></body></html>`))
