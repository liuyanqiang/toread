package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSiteHandlerServesFrontendOnDirectNavigation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STATIC_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("console"), 0600); err != nil {
		t.Fatal(err)
	}
	handler := siteHandler(&application{})
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/admins", 200},
		{"GET", "/assets/missing.js", 404},
		{"POST", "/admins", 405},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, w.Code, tc.status)
		}
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	cookie := sessionCookie("test", 60)
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatal("session cookie requires secure, HTTP-only, same-site scope")
	}
}
