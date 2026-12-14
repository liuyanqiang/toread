package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
)

func TestChangePassword(t *testing.T) {
	for _, tc := range []struct {
		name      string
		system    bool
		old, next string
	}{
		{"user", false, security.NewToken()[:6], security.NewToken()[:8]},
		{"system", true, security.NewToken(), strings.Repeat(security.NewToken()[:8], 16)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			digest, err := security.PasswordHash(tc.old)
			if err != nil {
				t.Fatal(err)
			}
			data := &domain.State{Admins: []domain.Admin{
				{ID: "other", Name: "其他用户", Status: "enabled", PasswordDigest: digest},
				{ID: "self", Name: "本人", Status: "enabled", PasswordDigest: digest, System: tc.system},
			}}
			until := time.Now().Add(time.Hour)
			st := &store{save: func(*domain.State) error { return nil }, data: data}
			app := &application{
				store: st,
				sessions: map[string]session{
					"first":  {userID: "self", expiresAt: until},
					"second": {userID: "self", expiresAt: until},
					"other":  {userID: "other", expiresAt: until},
				},
			}
			router := app.router()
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
				router.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("expected %d, got %d", want, rec.Code)
				}
				return rec
			}

			change("missing", tc.old, tc.next, http.StatusUnauthorized)
			change("first", security.NewToken(), tc.next, http.StatusBadRequest)
			change("first", nil, tc.next, http.StatusBadRequest)
			change("first", tc.old, nil, http.StatusBadRequest)
			change("first", tc.old, tc.old, http.StatusBadRequest)
			change("first", tc.old, security.NewToken()[:7], http.StatusBadRequest)
			change("first", tc.old, strings.Repeat("🌿", 65), http.StatusBadRequest)

			save := st.save
			st.save = func(*domain.State) error { return errors.New("write failed") }
			failed := change("first", tc.old, tc.next, http.StatusInternalServerError)
			st.save = save
			if len(failed.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("expected a write error without clearing the session cookie")
			}
			if st.data != data || len(app.sessions) != 3 || len(data.Audit) != 0 {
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
			saved := st.data
			hash := saved.Admins[1].PasswordDigest
			if !security.CheckPassword(tc.next, hash) || security.CheckPassword(tc.old, hash) || saved.Admins[0].PasswordDigest != digest {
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
