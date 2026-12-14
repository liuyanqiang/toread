package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
	"github.com/liuyanqiang/toread/api/internal/service"
)

func tokenOf(r *http.Request) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func sessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

func (app *application) lookupAccess(data *domain.State, token string) *service.Access {
	current, exists := app.sessions[token]
	if !exists {
		return nil
	}
	if current.expiresAt.After(time.Now()) {
		for _, entry := range data.Admins {
			if entry.ID == current.userID && entry.Status == "enabled" {
				return service.AccessFor(data, entry)
			}
		}
	}
	delete(app.sessions, token)
	return nil
}

func (app *application) revokeSessions(userID string) {
	for token, current := range app.sessions {
		if current.userID == userID {
			delete(app.sessions, token)
		}
	}
}

func sessionView(c *gin.Context) {
	state := request(c)
	state.reply = ok(service.SessionView(state.data, state.current))
}

func (app *application) logout(c *gin.Context) {
	delete(app.sessions, tokenOf(c.Request))
	request(c).reply = response{status: http.StatusNoContent, cookie: sessionCookie("", -1)}
}

func (app *application) login(c *gin.Context) {
	state := request(c)
	var current *service.Access
	var view any
	err := app.store.Transact(func(next *domain.State) error {
		var err error
		current, err = service.Login(next, state.input, app.dummyDigest)
		if err != nil {
			return err
		}
		view = service.SessionView(next, current)
		return nil
	})
	if err != nil {
		reject(c, err)
		return
	}
	token := security.NewToken()
	now := time.Now()
	delete(app.sessions, tokenOf(c.Request))
	for existing, current := range app.sessions {
		if !current.expiresAt.After(now) {
			delete(app.sessions, existing)
		}
	}

	app.sessions[token] = session{userID: current.UserID(), expiresAt: now.Add(sessionLifetime)}
	reply := ok(view)
	reply.cookie = sessionCookie(token, int(sessionLifetime/time.Second))
	state.reply = reply
}

func (app *application) changePassword(c *gin.Context) {
	state := request(c)
	if err := app.store.Transact(func(next *domain.State) error {
		return service.ChangePassword(next, state.current, state.input)
	}); err != nil {
		reject(c, err)
		return
	}
	app.revokeSessions(state.current.UserID())
	state.reply = response{status: http.StatusNoContent, cookie: sessionCookie("", -1)}
}
