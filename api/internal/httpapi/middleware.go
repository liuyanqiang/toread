package httpapi

import (
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/service"
)

// Keep the access decision and any subsequent transaction on the same snapshot.
// Body reads and response writes happen outside the lock in handleRequest.
func (app *application) withSnapshot(c *gin.Context) {
	app.mu.Lock()
	defer app.mu.Unlock()

	data, err := app.store.Snapshot(c.Request.Context())
	if err != nil {
		reject(c, err)
		return
	}
	state := request(c)
	state.data = data
	state.current = app.lookupAccess(data, tokenOf(c.Request))
	c.Next()
}

func requireSession(c *gin.Context) {
	if request(c).current == nil {
		reject(c, &apiError{status: http.StatusUnauthorized, message: "请先登录管理后台"})
	}
}

var resourceID = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

func validateID(c *gin.Context) {
	if id, exists := c.Params.Get("id"); exists && !resourceID.MatchString(id) {
		notFound(c)
	}
}

func requireKey(key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := service.RequireKey(request(c).current, key); err != nil {
			reject(c, err)
		}
	}
}

func requireResource(resource, operation string) gin.HandlerFunc {
	return func(c *gin.Context) {
		state := request(c)
		if err := service.RequireResourceKey(state.data, state.current, resource, operation); err != nil {
			reject(c, err)
		}
	}
}

func notFound(c *gin.Context) {
	reject(c, &apiError{status: http.StatusNotFound, message: "接口不存在"})
}
