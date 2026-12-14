package httpapi

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/service"
)

func localCredentialRequest(r *http.Request) bool {
	// The API listens on loopback. The Vite and Nginx proxies also append the
	// actual client IP, so an incoming LAN request cannot claim to be local.
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(ip).IsLoopback() {
		return false
	}
	host := (&url.URL{Host: r.Host}).Hostname()
	if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
		return false
	}
	for _, line := range r.Header.Values("X-Forwarded-For") {
		for _, addr := range strings.Split(line, ",") {
			if !net.ParseIP(strings.TrimSpace(addr)).IsLoopback() {
				return false
			}
		}
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	return true
}

func requireLocalRequest(c *gin.Context) {
	if !localCredentialRequest(c.Request) {
		reject(c, &apiError{status: http.StatusForbidden, message: "资源凭据仅限本机访问，请使用本机地址或 SSH 隧道"})
	}
}

func (app *application) resourceCredentials(c *gin.Context) {
	state := request(c)
	var result map[string]string
	if err := app.store.Transact(func(next *domain.State) error {
		var err error
		result, err = service.ResourceCredentials(next, state.current, c.Param("id"), state.input, app.credentialKey)
		return err
	}); err != nil {
		reject(c, err)
		return
	}
	if result == nil {
		state.reply = response{status: http.StatusNoContent}
		return
	}
	state.reply = ok(result)
}
