package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/domain"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func TestProtectedRoutes(t *testing.T) {
	db := &store{data: &domain.State{Admins: []domain.Admin{{ID: "user", Status: "enabled"}}}}
	app := &application{
		store:    db,
		sessions: map[string]session{"active": {userID: "user", expiresAt: time.Now().Add(time.Hour)}},
	}
	router := app.router()
	for _, route := range router.Routes() {
		switch route.Method + " " + route.Path {
		case "GET /api/session", "POST /api/login", "POST /api/logout":
			continue
		}
		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			path := strings.ReplaceAll(route.Path, ":id", "example")
			call := func(token string, want int) {
				t.Helper()
				req := httptest.NewRequest(route.Method, "http://127.0.0.1"+path, strings.NewReader("{}"))
				req.RemoteAddr = "127.0.0.1:1234"
				req.Header.Set("Content-Type", "application/json")
				if token != "" {
					req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
				}
				checkJSONResponse(t, router, req, want)
			}
			call("", http.StatusUnauthorized)
			switch route.Path {
			case "/api/options":
				call("active", http.StatusOK)
			case "/api/account/password":
				// All signed-in users can reach the password validation step.
				call("active", http.StatusBadRequest)
			default:
				call("active", http.StatusForbidden)
			}
		})
	}
}

func TestRecoveryReleasesSnapshotLock(t *testing.T) {
	app := &application{store: &store{data: &domain.State{}}}
	router := app.router()
	router.GET("/api/panic", func(c *gin.Context) {
		request(c).reply = response{cookie: sessionCookie("uncommitted", 60)}
		panic("private failure details")
	})
	rec := checkJSONResponse(t, router, httptest.NewRequest("GET", "/api/panic", nil), 500)
	if len(rec.Result().Cookies()) != 0 || strings.Contains(rec.Body.String(), "private failure details") {
		t.Fatal("recovery exposed uncommitted response data or a panic message")
	}
	if !app.mu.TryLock() {
		t.Fatal("request lock still held after recovery")
	}
	app.mu.Unlock()
	checkJSONResponse(t, router, httptest.NewRequest("GET", "/api/session", nil), 200)
}
