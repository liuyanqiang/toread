package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
	"github.com/liuyanqiang/toread/api/internal/service"
)

const credentialRoute = "/api/entries/db/credentials"

type credentialFixture struct {
	store                    *store
	app                      *application
	handler                  http.Handler
	login, account, password string
}

func newCredentialFixture(t *testing.T) *credentialFixture {
	t.Helper()
	key := make([]byte, security.CredentialKeySize)
	rand.Read(key)
	f := &credentialFixture{login: security.NewToken(), account: security.NewToken(), password: security.NewToken()}
	s, err := service.SeedState(f.login)
	if err != nil {
		t.Fatal(err)
	}
	s.Projects = []domain.Project{{ID: "p", Name: "项目", Status: "enabled"}, {ID: "q", Name: "其他项目", Status: "enabled"}}
	s.Services = []domain.Service{{ID: "svc", ProjectID: "p", Name: "服务", Status: "enabled"}}
	s.Entries = []domain.Entry{{
		ID: "db", Name: "测试库", ProjectID: "p", ServiceID: "svc", Kind: "database", Environment: "test", Status: "enabled",
		Engine: "mysql", Host: "one.invalid", Port: 3306, DatabaseNames: "app",
	}}
	until := time.Now().Add(time.Hour)
	f.store = &store{data: s, save: func(*domain.State) error { return nil }}
	f.app = &application{
		credentialKey: key,
		store:         f.store,
		sessions:      map[string]session{"owner": {userID: s.Admins[0].ID, expiresAt: until}},
	}
	for id, op := range map[string]string{"reader": "entries.update", "viewer": "entries.credential_view", "editor": "entries.credential_edit"} {
		s.Roles = append(s.Roles, domain.Role{ID: id, Status: "enabled", PermissionKeys: []string{"projects.access", "entries.read", op}})
		s.Admins = append(s.Admins, domain.Admin{ID: id, Name: id, Status: "enabled", RoleIDs: []string{id}, PasswordDigest: s.Admins[0].PasswordDigest})
		f.app.sessions[id] = session{userID: id, expiresAt: until}
	}
	f.handler = f.app.router()
	return f
}

func (f *credentialFixture) checkRedacted(t *testing.T, body string) {
	t.Helper()
	for _, secret := range []string{f.login, f.account, f.password, base64.StdEncoding.EncodeToString(f.app.credentialKey), "credentialCiphertext", security.CredentialVersion} {
		if secret != "" && strings.Contains(body, secret) {
			t.Fatal("unexpected credential disclosure")
		}
	}
}

func (f *credentialFixture) call(t *testing.T, user, method, path string, input map[string]any, status int, modify ...func(*http.Request)) string {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "http://localhost:5173"+path, bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:50123"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("X-Forwarded-For", "::1")
	req.AddCookie(&http.Cookie{Name: cookieName, Value: user})
	for _, change := range modify {
		change(req)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("%s %s as %s: got %d, want %d", method, path, user, rec.Code, status)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("response must not be cached")
	}
	if status == http.StatusNoContent && rec.Body.Len() != 0 {
		t.Fatal("unexpected response body")
	}
	if path == credentialRoute && status == http.StatusOK {
		var data map[string]string
		if json.Unmarshal(rec.Body.Bytes(), &data) != nil || len(data) != 2 || data["account"] != f.account || data["password"] != f.password {
			t.Fatal("unexpected credential response")
		}
	} else {
		f.checkRedacted(t, rec.Body.String())
	}
	return rec.Body.String()
}

func (f *credentialFixture) op(t *testing.T, user, operation string, status int, modify ...func(*http.Request)) {
	t.Helper()
	body := map[string]any{"operation": operation}
	if operation != "reveal" {
		body["currentPassword"] = f.login
	}
	if operation == "save" {
		body["account"] = f.account
		body["password"] = f.password
	}
	f.call(t, user, "POST", credentialRoute, body, status, modify...)
}

func TestDatabaseCredentialPermissions(t *testing.T) {
	f := newCredentialFixture(t)
	for _, key := range []string{"entries.credential_view", "entries.credential_edit"} {
		f.call(t, "owner", "PUT", "/api/roles/reader/permissions", map[string]any{
			"permissionKeys": []string{"projects.access", "entries.read", key},
		}, 403)
	}
	f.op(t, "unknown", "reveal", 401)
	f.call(t, "owner", "GET", credentialRoute, nil, 404)
	f.op(t, "viewer", "save", 403)
	f.op(t, "editor", "save", 403)
	f.op(t, "owner", "save", 204)
	stored := f.store.data.Entries[0]
	if !stored.HasCredentials || stored.CredentialCiphertext == "" {
		t.Fatal("credential not saved")
	}
	if !strings.Contains(f.call(t, "reader", "GET", "/api/entries", nil, 200), `"hasCredentials":true`) {
		t.Fatal("resource reader should see credential availability")
	}
	for _, op := range []string{"save", "reveal", "clear"} {
		f.op(t, "viewer", op, 403)
		f.op(t, "editor", op, 403)
		f.op(t, "reader", op, 403)
		if op != "reveal" {
			f.call(t, "owner", "POST", credentialRoute, map[string]any{"operation": op, "currentPassword": security.NewToken()}, 403)
			f.call(t, "owner", "POST", credentialRoute, map[string]any{"operation": op}, 403)
		}
	}
	f.op(t, "viewer", "clear", 403)
	f.op(t, "editor", "reveal", 403)
	f.op(t, "owner", "reveal", 200)
	for _, path := range []string{"/api/projects", "/api/services", "/api/entries", "/api/audit", "/api/dashboard"} {
		f.call(t, "owner", "GET", path, nil, 200)
	}
	raw, err := json.Marshal(f.store.data)
	if err != nil {
		t.Fatal(err)
	}
	f.checkRedacted(t, string(raw))
	f.op(t, "owner", "clear", 204)
	f.op(t, "owner", "reveal", 400)
	if current := f.store.data.Entries[0]; current.HasCredentials || current.CredentialCiphertext != "" {
		t.Fatal("expected credential removal")
	}
	log := f.store.data.Audit
	if len(log) != 3 || log[0].Action != "清除数据库凭据" || log[1].Action != "查看数据库凭据" || log[1].Actor != f.store.data.Admins[0].Name || log[2].Action != "保存数据库凭据" {
		t.Fatal("missing credential lifecycle audit")
	}
	raw, err = json.Marshal(log)
	if err != nil {
		t.Fatal(err)
	}
	f.checkRedacted(t, string(raw))
}

func TestAdministratorCredentialRead(t *testing.T) {
	for _, kind := range []string{"database", "ai_application", "security_audit"} {
		t.Run(kind, func(t *testing.T) {
			f := newCredentialFixture(t)
			s := f.store.data
			s.Entries[0].Kind = kind
			s.Roles = append(s.Roles, domain.Role{
				ID: "general", Code: service.GeneralAdminCode, Status: "enabled",
				PermissionKeys: []string{"projects.access", "entries.read"},
			})
			s.Admins = append(s.Admins, domain.Admin{ID: "operator", Status: "enabled", Name: "操作员", RoleIDs: []string{"general"}})
			f.app.sessions["operator"] = session{userID: "operator", expiresAt: time.Now().Add(time.Hour)}
			f.op(t, "owner", "save", 204)
			f.op(t, "owner", "reveal", 200)
			session := f.call(t, "operator", "GET", "/api/session", nil, 200)
			if !strings.Contains(session, "entries.credential_view") || strings.Contains(session, "entries.credential_edit") {
				t.Fatal("administrator must have view-only access to credentials")
			}
			f.op(t, "operator", "reveal", 200)
			f.op(t, "operator", "save", 403)
			f.op(t, "operator", "clear", 403)
			f.op(t, "operator", "reveal", 403, func(r *http.Request) { r.RemoteAddr = "192.0.2.4:4010" })
			f.call(t, "operator", "GET", "/api/entries", nil, 200)
			s = f.store.data
			if len(s.Audit) != 3 || s.Audit[0].Actor != "操作员" {
				t.Fatal("credential read must be audited exactly once")
			}
			general := &s.Roles[len(s.Roles)-1]
			general.Status = "disabled"
			f.op(t, "operator", "reveal", 403)
			general.Status, general.PermissionKeys = "enabled", []string{"projects.access"}
			f.op(t, "operator", "reveal", 403)
			general.Code, general.Name = "other", "管理员"
			general.PermissionKeys = []string{"projects.access", "entries.read", "entries.credential_view"}
			f.op(t, "operator", "reveal", 403)
		})
	}
}

func TestAdministratorCredentialRoleIsReserved(t *testing.T) {
	f := newCredentialFixture(t)
	s := f.store.data
	for i, r := range s.Roles {
		if r.ID == "reader" {
			s.Roles[i].PermissionKeys = []string{"iam.access", "roles.read", "roles.create", "roles.grant",
				"admins.read", "admins.assign", "admins.update", "projects.access", "entries.read"}
		}
	}
	f.call(t, "reader", "POST", "/api/roles", map[string]any{"code": service.GeneralAdminCode, "name": "管理员"}, 403)
	s.Roles = append(s.Roles, domain.Role{ID: "general", Code: service.GeneralAdminCode, Status: "enabled", PermissionKeys: []string{"projects.access", "entries.read"}})
	s.Admins = append(s.Admins, domain.Admin{ID: "operator", Status: "enabled", RoleIDs: []string{"general"}})
	f.call(t, "reader", "PUT", "/api/admins/viewer/roles", map[string]any{"roleIds": []string{"general"}}, 403)
	f.call(t, "reader", "PUT", "/api/admins/operator", map[string]any{"password": security.NewToken()}, 403)
	f.call(t, "reader", "PUT", "/api/roles/general/permissions", map[string]any{"permissionKeys": []string{}}, 403)
	f.call(t, "owner", "PUT", "/api/admins/viewer/roles", map[string]any{"roleIds": []string{"general"}}, 200)
	f.op(t, "owner", "save", 204)
	f.op(t, "viewer", "reveal", 200)
	f.call(t, "owner", "PUT", "/api/admins/viewer/roles", map[string]any{"roleIds": []string{"reader"}}, 200)
	f.op(t, "viewer", "reveal", 403)
}

func TestDatabaseCredentialLocalAndEnabled(t *testing.T) {
	f := newCredentialFixture(t)
	f.op(t, "owner", "save", 204)
	for name, change := range map[string]func(*http.Request){
		"nonlocal peer":    func(r *http.Request) { r.RemoteAddr = "192.0.2.4:8080" },
		"spoofed chain":    func(r *http.Request) { r.Header.Set("X-Forwarded-For", "127.0.0.1,192.0.2.4") },
		"multiple headers": func(r *http.Request) { r.Header.Add("X-Forwarded-For", "192.0.2.4") },
		"nonlocal host":    func(r *http.Request) { r.Host = "192.0.2.4:5173"; r.Header.Del("Origin") },
		"cross origin":     func(r *http.Request) { r.Header.Set("Origin", "http://example.invalid") },
		"other port":       func(r *http.Request) { r.Header.Set("Origin", "http://localhost:9000") },
	} {
		t.Run(name, func(t *testing.T) { f.op(t, "owner", "reveal", 403, change) })
	}
	for _, path := range []string{"/api/entries/db/status", "/api/services/svc/status", "/api/projects/p/status"} {
		f.call(t, "owner", "PATCH", path, map[string]any{"status": "disabled"}, 200)
		f.op(t, "owner", "reveal", 403)
		f.op(t, "owner", "save", 403)
		f.call(t, "owner", "PATCH", path, map[string]any{"status": "enabled"}, 200)
	}
	f.op(t, "owner", "reveal", 200)
	// An existing session must use the latest permissions after state refresh.
	refreshed := f.store.data.Clone()
	for i, role := range refreshed.Roles {
		if role.ID == domain.OwnerRole {
			refreshed.Roles[i].Status = "disabled"
		}
	}
	f.store.data = refreshed
	f.op(t, "owner", "reveal", 403)
}

func TestDatabaseCredentialBindingAndCommit(t *testing.T) {
	f := newCredentialFixture(t)
	f.op(t, "owner", "save", 204)
	const path = "/api/entries/db"
	for _, input := range []map[string]any{
		{"host": "two.invalid"}, {"port": 13306}, {"engine": "postgresql"}, {"databaseNames": "other"},
		{"environment": "prod"}, {"kind": "platform"}, {"url": "https://two.invalid"},
		{"serviceId": ""}, {"projectId": "q", "serviceId": ""},
	} {
		f.call(t, "owner", "PUT", path, input, 409)
	}
	f.call(t, "owner", "DELETE", path, nil, 409)
	for _, field := range []string{"password", "account", "credentialCiphertext"} {
		f.call(t, "owner", "PUT", path, map[string]any{field: security.NewToken()}, 400)
	}
	f.call(t, "owner", "PUT", path, map[string]any{"name": "新名称"}, 200)
	f.op(t, "owner", "reveal", 200)
	before := f.store.data
	save := f.store.save
	f.store.save = func(*domain.State) error { return errors.New("audit unavailable") }
	f.op(t, "owner", "reveal", 500)
	f.op(t, "owner", "clear", 500)
	if f.store.data != before {
		t.Fatal("failed transaction changed live state")
	}
	f.store.save = save
	f.op(t, "owner", "clear", 204)
	f.call(t, "owner", "PUT", path, map[string]any{"host": "two.invalid"}, 200)
	f.call(t, "owner", "DELETE", path, nil, 204)
}

func TestApplicationCredentials(t *testing.T) {
	for _, kind := range []string{"ai_application", "security_audit"} {
		t.Run(kind, func(t *testing.T) {
			f := newCredentialFixture(t)
			f.account = ""
			const path = "/api/entries/db"
			f.call(t, "owner", "PUT", path, map[string]any{
				"kind": kind, "applicationId": "test-id", "modelNames": "test-model",
			}, 200)
			f.op(t, "owner", "save", 204)
			f.call(t, "owner", "PUT", path, map[string]any{"applicationId": "other"}, 409)
			for _, user := range []string{"viewer", "editor", "reader"} {
				for _, op := range []string{"save", "clear", "reveal"} {
					f.op(t, user, op, 403)
				}
				f.call(t, user, "GET", "/api/entries", nil, 200)
			}
			f.op(t, "owner", "reveal", 200)
			f.op(t, "owner", "clear", 204)
		})
	}
}

func TestDatabaseCredentialKeyChange(t *testing.T) {
	f := newCredentialFixture(t)
	f.op(t, "owner", "save", 204)
	before := f.store.data
	original := f.app.credentialKey
	f.app.credentialKey = nil
	for _, op := range []string{"save", "clear", "reveal"} {
		f.op(t, "owner", op, 503)
	}
	f.app.credentialKey = make([]byte, security.CredentialKeySize)
	rand.Read(f.app.credentialKey)
	for _, op := range []string{"save", "clear", "reveal"} {
		f.op(t, "owner", op, 409)
	}
	if f.store.data != before {
		t.Fatal("key mismatch must not overwrite existing credentials")
	}
	f.app.credentialKey = original
	f.op(t, "owner", "reveal", 200)
}
