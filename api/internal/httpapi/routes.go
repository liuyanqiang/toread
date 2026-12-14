package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/service"
)

func (app *application) router() *gin.Engine {
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.UseRawPath = true
	router.UnescapePathValues = false
	_ = router.SetTrustedProxies(nil)
	router.Use(gin.CustomRecoveryWithWriter(nil, internalError), handleRequest, app.withSnapshot)
	router.NoRoute(requireSession, notFound)

	api := router.Group("/api")
	api.GET("/session", sessionView)
	api.POST("/login", app.login)
	api.POST("/logout", app.logout)

	protected := api.Group("", requireSession, validateID)
	protected.POST("/account/password", app.changePassword)
	protected.GET("/options", options)
	protected.GET("/dashboard", requireKey("dashboard.read"), dashboard)
	protected.GET("/audit", requireKey("audit.read"), audit)
	protected.GET("/dictionaries/:id/options", requireResource("dictionaries", "read"), dictionaryOptions)
	protected.POST("/entries/:id/credentials", requireLocalRequest, app.resourceCredentials)

	for _, resource := range []string{
		"admins", "roles", "modules", "menus", "projects", "services",
		"entries", "dictionaries", "dictionary-items",
	} {
		app.registerResource(protected.Group("/"+resource), resource)
	}
	return router
}

func (app *application) registerResource(group *gin.RouterGroup, resource string) {
	if resource != "dictionary-items" {
		group.GET("", requireResource(resource, "read"), func(c *gin.Context) {
			state := request(c)
			state.reply = ok(service.ListResource(state.data, state.current, resource))
		})
	}

	// Bind the permission and the write to the same operation.
	write := func(method, path, operation string) {
		group.Handle(method, path, requireResource(resource, operation), func(c *gin.Context) {
			app.mutate(c, resource, operation)
		})
	}
	write(http.MethodPost, "", "create")
	write(http.MethodPut, "/:id", "update")
	write(http.MethodDelete, "/:id", "delete")
	write(http.MethodPatch, "/:id/status", "toggle")
	switch resource {
	case "admins":
		write(http.MethodPut, "/:id/roles", "assign")
	case "roles":
		write(http.MethodPut, "/:id/permissions", "grant")
	}
}

func options(c *gin.Context) {
	state := request(c)
	state.reply = ok(service.OptionsFor(state.data, state.current))
}

func dashboard(c *gin.Context) {
	state := request(c)
	state.reply = ok(service.Dashboard(state.data, state.current))
}

func audit(c *gin.Context) {
	state := request(c)
	state.reply = ok(state.data.Audit)
}

func dictionaryOptions(c *gin.Context) {
	state := request(c)
	items, err := service.DictionaryOptions(state.data, c.Param("id"))
	if err != nil {
		reject(c, err)
		return
	}
	state.reply = ok(items)
}

func (app *application) mutate(c *gin.Context, resource, operation string) {
	state := request(c)
	id := c.Param("id")
	var result any
	if err := app.store.Transact(func(next *domain.State) error {
		var err error
		result, err = service.MutateResource(next, state.current, resource, operation, id, state.input)
		return err
	}); err != nil {
		reject(c, err)
		return
	}

	if resource == "admins" && id != "" {
		password, _ := state.input["password"].(string)
		if operation == "delete" || (operation == "toggle" && state.input["status"] == "disabled") ||
			(operation == "update" && password != "") {
			app.revokeSessions(id)
		}
	}
	switch operation {
	case "delete":
		state.reply = response{status: http.StatusNoContent}
	case "create":
		state.reply = response{status: http.StatusCreated, body: result}
	default:
		state.reply = ok(result)
	}
}
