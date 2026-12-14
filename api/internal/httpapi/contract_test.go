package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
	"github.com/liuyanqiang/toread/api/internal/service"
)

func checkJSONResponse(t *testing.T, handler http.Handler, req *http.Request, want int) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != want || rec.Header().Get("Location") != "" {
		t.Fatalf("%s %s returned %d, want %d without redirect", req.Method, req.RequestURI, rec.Code, want)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing cache or content sniffing protection")
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || !json.Valid(rec.Body.Bytes()) {
		t.Fatal("expected a JSON response")
	}
	if want >= 400 {
		var failure struct{ Message string }
		if json.Unmarshal(rec.Body.Bytes(), &failure) != nil || failure.Message == "" {
			t.Fatal("expected a JSON error message")
		}
		if want == 404 && failure.Message != "接口不存在" {
			t.Fatal("an unrecognized route reached a resource handler")
		}
	}
	return rec
}

func TestHTTPRouteContract(t *testing.T) {
	password := security.NewToken()
	initial, err := service.SeedState(password)
	if err != nil {
		t.Fatal(err)
	}
	db := &store{data: initial, save: func(*domain.State) error { return nil }}
	handler, err := New(db, nil)
	if err != nil {
		t.Fatal(err)
	}

	session := checkJSONResponse(t, handler, httptest.NewRequest("GET", "/api/session", nil), 200)
	var view map[string]json.RawMessage
	if json.Unmarshal(session.Body.Bytes(), &view) != nil || string(view["user"]) != "null" {
		t.Fatal("anonymous session must include a null user")
	}
	for _, path := range []string{"/api/unknown", "/api/entries", "/api/%73ession"} {
		checkJSONResponse(t, handler, httptest.NewRequest("GET", path, nil), 401)
	}

	login := func(want int) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"username": "admin", "password": password})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		return checkJSONResponse(t, handler, req, want)
	}
	cookies := login(200).Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected a session cookie")
	}
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/unknown"},
		{"GET", "/api/projects/"},
		{"GET", "/api//projects"},
		{"GET", "/api/dictionaries/bad.id/options"},
		{"GET", "/api/dictionaries/%65nvironment/options"},
		{"GET", "/api/dictionaries/a%2Fb/options"},
		{"DELETE", "/api/projects"},
	} {
		req := httptest.NewRequest(route.method, route.path, nil)
		req.AddCookie(cookies[0])
		checkJSONResponse(t, handler, req, 404)
	}

	db.save = func(*domain.State) error { return errors.New("private storage failure") }
	if strings.Contains(login(500).Body.String(), "private storage failure") {
		t.Fatal("storage details leaked to the client")
	}
}

func TestHTTPInputContract(t *testing.T) {
	handler, err := New(&store{data: &domain.State{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Even whitespace after a valid JSON object counts against the 64 KiB limit.
	atLimit := "{}" + strings.Repeat(" ", 64*1024-2)
	for _, tc := range []struct {
		name, method, path, contentType, body string
		status                                int
	}{
		{"missing type", "POST", "/api/projects", "", "{}", 415},
		{"wrong type", "PUT", "/api/projects/p", "text/plain", "{}", 415},
		{"array", "POST", "/api/projects", "application/json", "[]", 400},
		{"null", "PATCH", "/api/projects/p/status", "application/json", "null", 400},
		{"trailing object", "POST", "/api/projects", "application/json", "{} {}", 400},
		{"at limit", "POST", "/api/projects", "application/json", atLimit, 401},
		{"over limit", "POST", "/api/projects", "application/json", atLimit + " ", 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			checkJSONResponse(t, handler, req, tc.status)
		})
	}
}
