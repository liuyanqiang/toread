package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
	"github.com/liuyanqiang/toread/api/internal/service"
)

func TestSessionLifecycle(t *testing.T) {
	password := security.NewToken()
	initial, err := service.SeedState(password)
	if err != nil {
		t.Fatal(err)
	}
	db := &store{data: initial, save: func(*domain.State) error { return domain.ErrConflict }}
	handler, err := New(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	call := func(method, path string, input any, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("%s %s got %d, want %d", method, path, out.Code, want)
		}
		for _, secret := range []string{password, initial.Admins[0].PasswordDigest, "passwordDigest"} {
			if bytes.Contains(out.Body.Bytes(), []byte(secret)) {
				t.Fatal("login details must remain private")
			}
		}
		return out
	}
	input := map[string]string{"username": "admin", "password": password}
	call("GET", "projects", nil, 401)
	call("POST", "login", map[string]string{"username": "admin", "password": "bad"}, 401)
	conflict := call("POST", "login", input, 409)
	if len(conflict.Result().Cookies()) != 0 || db.data.Admins[0].LastLoginAt != nil || len(db.data.Audit) != 0 {
		t.Fatal("failed login transaction issued a session or changed state")
	}
	db.save = func(*domain.State) error { return nil }
	login := call("POST", "login", input, 200)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].Name != cookieName || cookies[0].Value == "" {
		t.Fatal("missing secure session cookie")
	}
	cookie = cookies[0]
	if db.data.Admins[0].LastLoginAt == nil || len(db.data.Audit) != 1 || db.data.Audit[0].Action != "登录" {
		t.Fatal("login was not persisted with its audit")
	}
	session := call("GET", "session", nil, 200)
	if !bytes.Equal(login.Body.Bytes(), session.Body.Bytes()) {
		t.Fatal("login and session views differ")
	}
	call("GET", "projects", nil, 200)
	call("POST", "logout", nil, 204)
	call("GET", "projects", nil, 401)
}
