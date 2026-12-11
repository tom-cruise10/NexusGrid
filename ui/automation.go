package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const automationPrefix = "nexus_"
const webdriverSessionPath = "/wd/hub/session"

type automationCleanupKey struct{}

var automationID = regexp.MustCompile("^[a-f0-9]{24}$")
var webdriverSessionID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

const activeAutomationToken = "(expires = 0 OR expires > ?)"

type automationToken struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
	Quota   int    `json:"quota"`
}

func (g *loginGate) listAutomationTokens(w http.ResponseWriter, r *http.Request) {
	rows, err := g.db.QueryContext(r.Context(), "SELECT id, name, expires, COALESCE(quota,-1) FROM automation_tokens LEFT JOIN automation_quotas ON token_id = id WHERE "+activeAutomationToken+" ORDER BY name, id", time.Now().Unix())
	if err != nil {
		adminFailure(w, err)
		return
	}
	defer rows.Close()
	tokens := make([]automationToken, 0)
	for rows.Next() {
		var token automationToken
		if err := rows.Scan(&token.ID, &token.Name, &token.Expires, &token.Quota); err != nil {
			adminFailure(w, err)
			return
		}
		tokens = append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		adminFailure(w, err)
		return
	}
	adminJSON(w, tokens)
}

func (g *loginGate) createAutomationToken(w http.ResponseWriter, r *http.Request, actor loginSession) {
	var input struct {
		Name         string `json:"name"`
		Days         int    `json:"days"`
		NeverExpires bool   `json:"neverExpires"`
	}
	if !adminInput(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	validLifetime := input.NeverExpires && input.Days == 0 || !input.NeverExpires && input.Days >= 1 && input.Days <= 90
	if input.Name == "" || len(input.Name) > 64 || !validLifetime {
		http.Error(w, "Enter a name of up to 64 bytes and choose 1 to 90 days or Never expires", http.StatusBadRequest)
		return
	}
	var random [44]byte
	if _, err := rand.Read(random[:]); err != nil {
		adminFailure(w, err)
		return
	}
	token := automationToken{
		ID: hex.EncodeToString(random[:12]), Name: input.Name, Quota: -1,
	}
	if !input.NeverExpires {
		token.Expires = time.Now().Add(time.Duration(input.Days) * 24 * time.Hour).Unix()
	}
	secret := automationPrefix + base64.RawURLEncoding.EncodeToString(random[12:])
	digest := sha256.Sum256([]byte(secret))
	result, err := g.db.ExecContext(r.Context(), `INSERT INTO automation_tokens (id, name, digest, expires)
		SELECT ?, ?, ?, ? WHERE (SELECT COUNT(*) FROM automation_tokens WHERE `+activeAutomationToken+`) < 128`,
		token.ID, token.Name, digest[:], token.Expires, time.Now().Unix())
	if err != nil {
		adminFailure(w, err)
		return
	}
	if count, _ := result.RowsAffected(); count != 1 {
		http.Error(w, "Active automation token limit reached", http.StatusConflict)
		return
	}
	log.Printf("[ADMIN] automation token created id=%s actor=%q", token.ID, actor.user)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	adminJSON(w, struct {
		automationToken
		Secret string `json:"secret"`
	}{token, secret})
}

func (g *loginGate) revokeAutomationToken(w http.ResponseWriter, r *http.Request, actor loginSession, id string) {
	if !automationID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if err := g.deleteAutomationToken(r.Context(), id); err != nil {
		adminFailure(w, err)
		return
	}
	log.Printf("[ADMIN] automation token revoked id=%s actor=%q", id, actor.user)
	w.WriteHeader(http.StatusNoContent)
}

func (g *loginGate) deleteAutomationToken(ctx context.Context, id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM automation_tokens WHERE id = ?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM automation_sessions WHERE token_id = ?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM automation_quotas WHERE token_id = ?", id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if session, ok := g.automation[id]; ok {
		session.cancel()
		delete(g.automation, id)
	}
	return nil
}

func (g *loginGate) authenticateAutomation(ctx context.Context, secret string) (string, loginSession, bool) {
	if g.db == nil || !strings.HasPrefix(secret, automationPrefix) || len(secret) != len(automationPrefix)+43 {
		return "", loginSession{}, false
	}
	digest := sha256.Sum256([]byte(secret))
	g.mu.Lock()
	defer g.mu.Unlock()
	var id, name string
	var expires int64
	if err := g.db.QueryRowContext(ctx, "SELECT id, name, expires FROM automation_tokens WHERE digest = ? AND "+activeAutomationToken,
		digest[:], time.Now().Unix()).Scan(&id, &name, &expires); err != nil {
		return "", loginSession{}, false
	}
	if session, ok := g.automation[id]; ok {
		return id, session, session.ctx.Err() == nil
	}
	if g.automation == nil {
		g.automation = make(map[string]loginSession)
	}
	for tokenID, session := range g.automation {
		if session.ctx.Err() != nil {
			delete(g.automation, tokenID)
		}
	}
	var lifetime context.Context
	var cancel context.CancelFunc
	if expires == 0 {
		lifetime, cancel = context.WithCancel(context.Background())
	} else {
		lifetime, cancel = context.WithDeadline(context.Background(), time.Unix(expires, 0))
	}
	session := loginSession{user: name, ctx: lifetime, cancel: cancel}
	g.automation[id] = session
	return id, session, true
}

func (g *loginGate) automationRequest(w http.ResponseWriter, r *http.Request, next http.Handler, secret string) {
	id, session, ok := g.authenticateAutomation(r.Context(), secret)
	if !ok {
		http.Error(w, "Invalid or expired automation token", http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == webdriverSessionPath {
		var quota int
		if err := g.db.QueryRowContext(r.Context(), "SELECT COALESCE((SELECT quota FROM automation_quotas WHERE token_id = ?), -1)", id).Scan(&quota); err != nil {
			http.Error(w, "Could not read client quota", http.StatusServiceUnavailable)
			return
		}
		r.Header.Set("X-Nexus-Client-Quota", id+":"+strconv.Itoa(quota))
		if !allowAutomationCapabilities(w, r) {
			return
		}
		g.serveSession(w, r, next, session, func(sessionID, endpoint string) (string, error) {
			if err := g.recordAutomationSession(r.Context(), id, sessionID); err != nil {
				return "", err
			}
			if endpoint == "" {
				return "", nil
			}
			return g.issueCDPTicket(id, endpoint), nil
		})
		return
	}
	suffix, ok := strings.CutPrefix(r.URL.Path, webdriverSessionPath+"/")
	viewID, viewRequest := strings.CutPrefix(r.URL.Path, viewAutomationPrefix)
	if viewRequest && r.Method == http.MethodPost && webdriverSessionID.MatchString(viewID) {
		suffix, ok = viewID, true
	} else {
		viewRequest = false
	}
	if r.Method == http.MethodGet && strings.EqualFold(r.Header.Get("Upgrade"), "websocket") && strings.HasPrefix(r.URL.Path, bidiPrefix) {
		suffix = strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, bidiPrefix), "/")
		ok = !strings.Contains(suffix, "/")
	}
	sessionID, _, _ := strings.Cut(suffix, "/")
	if !ok || !webdriverSessionID.MatchString(sessionID) || path.Clean(r.URL.Path) != strings.TrimSuffix(r.URL.Path, "/") {
		http.Error(w, "Automation token is scoped to its WebDriver sessions", http.StatusForbidden)
		return
	}
	var owner string
	if err := g.db.QueryRowContext(r.Context(), "SELECT token_id FROM automation_sessions WHERE id = ?", sessionID).Scan(&owner); err != nil || owner != id {
		http.Error(w, "Browser session is unavailable to this token", http.StatusForbidden)
		return
	}
	if viewRequest {
		g.createVNCView(w, r, sessionID)
		return
	}
	if r.Method == http.MethodDelete && suffix == sessionID {
		r = r.WithContext(context.WithValue(r.Context(), automationCleanupKey{}, func(ctx context.Context) {
			if _, err := g.db.ExecContext(ctx, "DELETE FROM automation_sessions WHERE id = ? AND token_id = ?", sessionID, id); err != nil {
				log.Printf("[AUTOMATION] session ownership cleanup failed: %v", err)
			}
		}))
	}
	g.serveSession(w, r, next, session, nil)
}

func allowAutomationCapabilities(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	data, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	var body map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err != nil || decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid automation session request", http.StatusBadRequest)
		return false
	}
	if hasRestrictedAutomationCapabilities(body) {
		http.Error(w, "Automation clients cannot override container settings or artifact names", http.StatusForbidden)
		return false
	}
	data, err = json.Marshal(body)
	if err != nil {
		http.Error(w, "Invalid automation session request", http.StatusBadRequest)
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.ContentLength = int64(len(data))
	return true
}

func hasRestrictedAutomationCapabilities(value any) bool {
	switch container := value.(type) {
	case map[string]any:
		for key, child := range container {
			switch strings.ToLower(key) {
			case "additionalnetworks", "applicationcontainers", "hostsentries", "dnsservers", "containerhostname", "env", "videoname", "logname", "s3keypattern":
				return true
			}
			if hasRestrictedAutomationCapabilities(child) {
				return true
			}
		}
	case []any:
		for _, child := range container {
			if hasRestrictedAutomationCapabilities(child) {
				return true
			}
		}
	}
	return false
}

func (g *loginGate) recordAutomationSession(ctx context.Context, tokenID, sessionID string) error {
	if !webdriverSessionID.MatchString(sessionID) {
		return errors.New("invalid session identifier from grid")
	}
	now := time.Now()
	if _, err := g.db.ExecContext(ctx, "DELETE FROM automation_sessions WHERE created < ?", now.Add(-7*24*time.Hour).Unix()); err != nil {
		return err
	}
	result, err := g.db.ExecContext(ctx, `INSERT OR IGNORE INTO automation_sessions (id, token_id, created)
		SELECT ?, id, ? FROM automation_tokens WHERE id = ? AND `+activeAutomationToken, sessionID, now.Unix(), tokenID, now.Unix())
	if err != nil {
		return fmt.Errorf("record automation session: %w", err)
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("automation session could not be registered")
	}
	return nil
}

func (g *loginGate) updateAutomationQuota(w http.ResponseWriter, r *http.Request, actor loginSession, id string) {
	var input struct {
		Limit *int `json:"limit"`
	}
	if !automationID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	if !adminInput(w, r, &input) {
		return
	}
	if input.Limit == nil || *input.Limit < -1 || *input.Limit > 1000 {
		http.Error(w, "Use -1 for unlimited or a limit from 0 to 1000", 400)
		return
	}
	ctx := r.Context()
	var result sql.Result
	var err error
	if *input.Limit == -1 {
		result, err = g.db.ExecContext(ctx, "DELETE FROM automation_quotas WHERE token_id = ?", id)
	} else {
		result, err = g.db.ExecContext(ctx, "INSERT INTO automation_quotas (token_id,quota) SELECT id, ? FROM automation_tokens WHERE id = ? AND "+activeAutomationToken+" ON CONFLICT(token_id) DO UPDATE SET quota=excluded.quota", *input.Limit, id, time.Now().Unix())
	}
	if err != nil {
		adminFailure(w, err)
		return
	}
	if count, _ := result.RowsAffected(); count == 0 && *input.Limit != -1 {
		http.NotFound(w, r)
		return
	}
	log.Printf("[ADMIN] automation quota updated id=%s actor=%q limit=%d", id, actor.user, *input.Limit)
	w.WriteHeader(http.StatusNoContent)
}
