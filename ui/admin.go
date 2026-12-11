package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type browserCatalog struct {
	path string
	mu   sync.Mutex
}

type configuredBrowser struct {
	Name     string              `json:"name"`
	Default  string              `json:"default"`
	Versions []configuredVersion `json:"versions"`
}

type configuredVersion struct {
	Name     string `json:"name"`
	ShmMiB   int64  `json:"shmMiB"`
	TmpfsMiB int64  `json:"tmpfsMiB"`
}

const mib = 1024 * 1024

func readBrowserResource(name string, raw json.RawMessage) configuredVersion {
	var resources struct {
		ShmSize int64             `json:"shmSize"`
		Tmpfs   map[string]string `json:"tmpfs"`
	}
	_ = json.Unmarshal(raw, &resources)
	item := configuredVersion{Name: name, ShmMiB: resources.ShmSize / mib}
	for _, part := range strings.Split(resources.Tmpfs["/tmp"], ",") {
		if value, ok := strings.CutPrefix(part, "size="); ok && strings.HasSuffix(value, "m") {
			item.TmpfsMiB, _ = strconv.ParseInt(strings.TrimSuffix(value, "m"), 10, 64)
		}
	}
	return item
}

func (c *browserCatalog) read() (map[string]json.RawMessage, []byte, error) {
	data, err := os.ReadFile(c.path)
	if err != nil {
		return nil, nil, err
	}
	var catalog map[string]json.RawMessage
	if err = json.Unmarshal(data, &catalog); err != nil || catalog == nil {
		return nil, nil, errors.New("invalid browser configuration")
	}
	return catalog, data, nil
}

func (c *browserCatalog) list() ([]configuredBrowser, error) {
	catalog, _, err := c.read()
	if err != nil {
		return nil, err
	}
	browsers := make([]configuredBrowser, 0, len(catalog))
	for name, raw := range catalog {
		var spec struct {
			Default  string
			Versions map[string]json.RawMessage
		}
		if err := json.Unmarshal(raw, &spec); err != nil {
			return nil, err
		}
		item := configuredBrowser{Name: name, Default: spec.Default, Versions: make([]configuredVersion, 0, len(spec.Versions))}
		for version, raw := range spec.Versions {
			item.Versions = append(item.Versions, readBrowserResource(version, raw))
		}
		sort.Slice(item.Versions, func(i, j int) bool { return item.Versions[i].Name < item.Versions[j].Name })
		browsers = append(browsers, item)
	}
	sort.Slice(browsers, func(i, j int) bool { return browsers[i].Name < browsers[j].Name })
	return browsers, nil
}

var errUnknownBrowserVersion = errors.New("choose an existing browser and version")

type browserChange struct {
	Browser  string `json:"browser"`
	Version  string `json:"version"`
	Action   string `json:"action"`
	ShmMiB   *int64 `json:"shmMiB"`
	TmpfsMiB *int64 `json:"tmpfsMiB"`
}

func (c *browserCatalog) update(change browserChange) error {
	name, version := change.Browser, change.Version
	c.mu.Lock()
	defer c.mu.Unlock()
	catalog, _, err := c.read()
	if err != nil {
		return err
	}
	raw, ok := catalog[name]
	if !ok {
		return errUnknownBrowserVersion
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var versions map[string]json.RawMessage
	if err := json.Unmarshal(fields["versions"], &versions); err != nil {
		return err
	}
	entry, ok := versions[version]
	if !ok || string(entry) == "null" || version == "" {
		return errUnknownBrowserVersion
	}
	switch change.Action {
	case "default":
		current, _ := json.Marshal(version)
		if string(fields["default"]) == string(current) {
			return nil
		}
		fields["default"] = current
	case "resources":
		versions[version], err = updatedResources(entry, change)
		if err != nil {
			return err
		}
		fields["versions"], err = json.Marshal(versions)
		if err != nil {
			return err
		}
	}
	catalog[name], err = json.Marshal(fields)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		return err
	}
	return replaceConfigFile(c.path, append(data, '\n'))
}

func updatedResources(entry json.RawMessage, change browserChange) (json.RawMessage, error) {
	var config map[string]json.RawMessage
	if err := json.Unmarshal(entry, &config); err != nil {
		return nil, err
	}
	if change.ShmMiB != nil {
		shm, _ := json.Marshal(*change.ShmMiB * mib)
		config["shmSize"] = shm
	}
	if change.TmpfsMiB == nil {
		return json.Marshal(config)
	}
	tmpfs := map[string]string{}
	if raw, ok := config["tmpfs"]; ok {
		if err := json.Unmarshal(raw, &tmpfs); err != nil {
			return nil, err
		}
		if tmpfs == nil {
			tmpfs = map[string]string{}
		}
	}
	var options []string
	for _, option := range strings.Split(tmpfs["/tmp"], ",") {
		if option != "" && !strings.HasPrefix(option, "size=") {
			options = append(options, option)
		}
	}
	if *change.TmpfsMiB > 0 {
		options = append(options, fmt.Sprintf("size=%dm", *change.TmpfsMiB))
	}
	if len(options) == 0 {
		delete(tmpfs, "/tmp")
	} else {
		tmpfs["/tmp"] = strings.Join(options, ",")
	}
	if len(tmpfs) == 0 {
		delete(config, "tmpfs")
	} else {
		config["tmpfs"], _ = json.Marshal(tmpfs)
	}
	return json.Marshal(config)
}

func replaceConfigFile(path string, data []byte) error {
	mode := os.FileMode(0600)
	info, err := os.Stat(path)
	if err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".browsers-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(mode); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (g *loginGate) admin(w http.ResponseWriter, r *http.Request, token string) {
	g.mu.Lock()
	actor, ok := g.sessions[token]
	g.mu.Unlock()
	if g.db == nil || !ok || actor.ctx.Err() != nil || actor.role != roleAdmin {
		http.Error(w, "Administrator access required", http.StatusForbidden)
		return
	}
	switch {
	case strings.HasPrefix(r.URL.Path, viewAdminPrefix) && r.Method == http.MethodPost:
		g.createVNCView(w, r, strings.TrimPrefix(r.URL.Path, viewAdminPrefix))
	case r.URL.Path == "/admin/accounts" && r.Method == http.MethodGet:
		g.listAccounts(w, r)
	case r.URL.Path == "/admin/accounts" && r.Method == http.MethodPost:
		g.updateAccount(w, r, actor, token)
	case r.URL.Path == "/admin/automation-tokens" && r.Method == http.MethodGet:
		g.listAutomationTokens(w, r)
	case r.URL.Path == "/admin/automation-tokens" && r.Method == http.MethodPost:
		g.createAutomationToken(w, r, actor)
	case strings.HasPrefix(r.URL.Path, "/admin/automation-tokens/") && strings.HasSuffix(r.URL.Path, "/quota") && r.Method == http.MethodPost:
		g.updateAutomationQuota(w, r, actor, strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/admin/automation-tokens/"), "/quota"))
	case strings.HasPrefix(r.URL.Path, "/admin/automation-tokens/") && r.Method == http.MethodDelete:
		g.revokeAutomationToken(w, r, actor, strings.TrimPrefix(r.URL.Path, "/admin/automation-tokens/"))
	case r.URL.Path == "/admin/browsers" && r.Method == http.MethodGet:
		g.listBrowsers(w)
	case r.URL.Path == "/admin/browsers" && r.Method == http.MethodPost:
		g.updateBrowser(w, r, actor)
	case r.URL.Path == "/admin/browsers/export" && r.Method == http.MethodGet && g.catalog != nil:
		_, data, err := g.catalog.read()
		if err != nil {
			adminFailure(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="browsers.json"`)
		_, _ = w.Write(data)
	case r.URL.Path == "/admin/grid" && r.Method == http.MethodGet:
		g.gridInfo(w, r)
	case r.URL.Path == "/admin/grid/containers" && r.Method == http.MethodGet:
		g.gridContainers(w, r)
	case r.URL.Path == "/admin/grid/limit" && r.Method == http.MethodPost && g.limitPath != "":
		g.updateLimit(w, r, actor)
	default:
		http.NotFound(w, r)
	}
}

func adminJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func adminFailure(w http.ResponseWriter, err error) {
	log.Printf("[ADMIN] %v", err)
	http.Error(w, "Management action failed", http.StatusServiceUnavailable)
}

func adminInput(w http.ResponseWriter, r *http.Request, value interface{}) bool {
	reader := http.MaxBytesReader(w, r.Body, 4096)
	d := json.NewDecoder(reader)
	d.DisallowUnknownFields()
	if d.Decode(value) != nil || d.Decode(new(interface{})) != io.EOF {
		http.Error(w, "Invalid management request", http.StatusBadRequest)
		return false
	}
	return true
}

func (g *loginGate) listAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := g.db.QueryContext(r.Context(), "SELECT username, role, status FROM accounts ORDER BY username")
	if err != nil {
		adminFailure(w, err)
		return
	}
	defer rows.Close()
	accounts := []account{}
	for rows.Next() {
		var item account
		if err := rows.Scan(&item.Username, &item.Role, &item.Status); err != nil {
			adminFailure(w, err)
			return
		}
		accounts = append(accounts, item)
	}
	if err := rows.Err(); err != nil {
		adminFailure(w, err)
		return
	}
	adminJSON(w, accounts)
}

func (g *loginGate) updateAccount(w http.ResponseWriter, r *http.Request, actor loginSession, token string) {
	var body struct {
		Username string `json:"username"`
		Action   string `json:"action"`
	}
	if !adminInput(w, r, &body) {
		return
	}
	if !accountName.MatchString(body.Username) || body.Username == actor.user {
		http.Error(w, "Choose a different valid account", http.StatusBadRequest)
		return
	}
	var from, to string
	switch body.Action {
	case "approve":
		from, to = accountPending, accountActive
	case "disable":
		from, to = accountActive, accountDisabled
	case "enable":
		from, to = accountDisabled, accountActive
	default:
		http.Error(w, "Unknown account action", http.StatusBadRequest)
		return
	}
	changed, err := g.changeAccount(r.Context(), token, body.Username, from, to)
	if err != nil {
		adminFailure(w, err)
		return
	}
	if !changed {
		http.Error(w, "Account state changed or action is unavailable", http.StatusConflict)
		return
	}
	log.Printf("[ADMIN] account action=%s actor=%q target=%q", body.Action, actor.user, body.Username)
	w.WriteHeader(http.StatusNoContent)
}

func (g *loginGate) changeAccount(ctx context.Context, token, username, from, to string) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	actor, ok := g.sessions[token]
	if !ok || actor.ctx.Err() != nil || actor.role != roleAdmin {
		return false, nil
	}
	result, err := g.db.ExecContext(ctx,
		"UPDATE accounts SET status = ? WHERE username = ? AND role = ? AND status = ?", to, username, roleOperator, from)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return false, err
	}
	if to == accountDisabled {
		for sessionToken, session := range g.sessions {
			if session.user == username {
				session.cancel()
				delete(g.sessions, sessionToken)
			}
		}
	}
	return true, nil
}

func (g *loginGate) listBrowsers(w http.ResponseWriter) {
	if g.catalog == nil {
		adminJSON(w, map[string]bool{"configured": false})
		return
	}
	items, err := g.catalog.list()
	if err != nil {
		adminFailure(w, err)
		return
	}
	adminJSON(w, struct {
		Configured bool                `json:"configured"`
		Browsers   []configuredBrowser `json:"browsers"`
	}{true, items})
}

func (g *loginGate) updateBrowser(w http.ResponseWriter, r *http.Request, actor loginSession) {
	if g.catalog == nil {
		http.NotFound(w, r)
		return
	}
	var body browserChange
	if !adminInput(w, r, &body) {
		return
	}
	if (body.Action != "default" && body.Action != "resources") ||
		(body.ShmMiB != nil && (*body.ShmMiB < 0 || *body.ShmMiB > 4096)) ||
		(body.TmpfsMiB != nil && (*body.TmpfsMiB < 0 || *body.TmpfsMiB > 4096)) {
		http.Error(w, "Invalid browser action or resource size", http.StatusBadRequest)
		return
	}
	if err := g.catalog.update(body); err != nil {
		if errors.Is(err, errUnknownBrowserVersion) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else {
			adminFailure(w, err)
		}
		return
	}
	log.Printf("[ADMIN] browser action=%s actor=%q browser=%q version=%q", body.Action, actor.user, body.Browser, body.Version)
	w.WriteHeader(http.StatusNoContent)
}

func (g *loginGate) gridInfo(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	target := statusURI.ResolveReference(&url.URL{Path: "/ping"})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		adminFailure(w, err)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		adminFailure(w, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		adminFailure(w, fmt.Errorf("grid ping returned %d", resp.StatusCode))
		return
	}
	var info struct {
		Version        string `json:"version"`
		Uptime         string `json:"uptime"`
		LastReloadTime string `json:"lastReloadTime"`
		LimitEditable  bool   `json:"limitEditable"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&info); err != nil {
		adminFailure(w, err)
		return
	}
	info.LimitEditable = g.limitPath != ""
	adminJSON(w, info)
}

func (g *loginGate) updateLimit(w http.ResponseWriter, r *http.Request, actor loginSession) {
	var body struct {
		Limit *int `json:"limit"`
	}
	if !adminInput(w, r, &body) {
		return
	}
	if body.Limit == nil || *body.Limit < 0 {
		http.Error(w, "Enter a nonnegative whole number", http.StatusBadRequest)
		return
	}
	data, err := json.Marshal(body)
	if err != nil {
		adminFailure(w, err)
		return
	}
	if err := replaceConfigFile(g.limitPath, append(data, '\n')); err != nil {
		adminFailure(w, err)
		return
	}
	log.Printf("[ADMIN] concurrency limit actor=%q limit=%d", actor.user, *body.Limit)
	w.WriteHeader(http.StatusNoContent)
}

func (g *loginGate) gridContainers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	target := statusURI.ResolveReference(&url.URL{Path: "/internal/grid/containers"})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		adminFailure(w, err)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		adminFailure(w, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		adminJSON(w, map[string]bool{"configured": false})
		return
	}
	if resp.StatusCode != http.StatusOK {
		adminFailure(w, fmt.Errorf("grid inventory returned %d", resp.StatusCode))
		return
	}
	var data []json.RawMessage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		adminFailure(w, err)
		return
	}
	adminJSON(w, struct {
		Configured bool              `json:"configured"`
		Containers []json.RawMessage `json:"containers"`
	}{true, data})
}
