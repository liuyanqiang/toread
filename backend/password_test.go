package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChangePassword(t *testing.T) {
	for _, tc := range []struct {
		name      string
		system    bool
		old, next string
	}{
		{"user", false, newToken()[:6], newToken()[:8]},
		{"system", true, newToken(), strings.Repeat(newToken()[:8], 16)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			digest, err := passwordHash(tc.old)
			if err != nil {
				t.Fatal(err)
			}
			data := &state{Admins: []admin{
				{ID: "other", Name: "其他用户", Status: "enabled", PasswordDigest: digest},
				{ID: "self", Name: "本人", Status: "enabled", PasswordDigest: digest, System: tc.system},
			}}
			until := time.Now().Add(time.Hour)
			app := &application{
				store: &store{save: func(*state) error { return nil }, data: data},
				sessions: map[string]session{
					"first":  {userID: "self", expiresAt: until},
					"second": {userID: "self", expiresAt: until},
					"other":  {userID: "other", expiresAt: until},
				},
			}
			change := func(token string, old, next any, want int) *httptest.ResponseRecorder {
				t.Helper()
				body, err := json.Marshal(map[string]any{
					"currentPassword": old, "newPassword": next, "id": "other",
				})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest(http.MethodPost, "/api/account/password", bytes.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
				rec := httptest.NewRecorder()
				app.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("expected %d, got %d", want, rec.Code)
				}
				return rec
			}

			change("missing", tc.old, tc.next, http.StatusUnauthorized)
			change("first", newToken(), tc.next, http.StatusBadRequest)
			change("first", nil, tc.next, http.StatusBadRequest)
			change("first", tc.old, nil, http.StatusBadRequest)
			change("first", tc.old, tc.old, http.StatusBadRequest)
			change("first", tc.old, newToken()[:7], http.StatusBadRequest)
			change("first", tc.old, strings.Repeat("🌿", 65), http.StatusBadRequest)

			save := app.store.save
			app.store.save = func(*state) error { return errors.New("write failed") }
			reply, err := app.changePassword(app.lookupAccess(data, "first"), map[string]any{
				"currentPassword": tc.old, "newPassword": tc.next,
			})
			app.store.save = save
			if err == nil || reply.cookie != nil {
				t.Fatal("expected a write error without clearing the session cookie")
			}
			if app.store.data != data || len(app.sessions) != 3 || len(data.Audit) != 0 {
				t.Fatal("rejected changes must preserve account, audit and sessions")
			}

			rec := change("first", tc.old, tc.next, http.StatusNoContent)
			cookies := rec.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != cookieName || cookies[0].Value != "" || cookies[0].MaxAge >= 0 || rec.Body.Len() != 0 {
				t.Fatal("expected an empty response that clears the session cookie")
			}
			if len(app.sessions) != 1 || app.sessions["other"].userID != "other" {
				t.Fatal("expected only the other user's session to remain")
			}
			saved := app.store.data
			hash := saved.Admins[1].PasswordDigest
			if !checkPassword(tc.next, hash) || checkPassword(tc.old, hash) || saved.Admins[0].PasswordDigest != digest {
				t.Fatal("only the authenticated user's password should change")
			}
			if len(saved.Audit) != 1 || saved.Audit[0].Actor != "本人" || saved.Audit[0].Target != "本人" {
				t.Fatal("missing password change audit")
			}
			audit, err := json.Marshal(saved.Audit)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{tc.old, tc.next, digest, hash} {
				if bytes.Contains(audit, []byte(secret)) {
					t.Fatal("audit contained a password or digest")
				}
			}
		})
	}
}
