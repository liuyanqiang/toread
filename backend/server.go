package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
)

const (
	cookieName      = "admin_console_session"
	sessionLifetime = 8 * time.Hour
	maxInputBytes   = 64 * 1024
)

var resourceRoute = regexp.MustCompile(`^/api/(admins|roles|modules|menus)(?:/([a-zA-Z0-9_-]+)(?:/([a-z]+))?)?$`)

type apiError struct {
	status  int
	message string
}

func (err *apiError) Error() string { return err.message }

type session struct {
	userID    string
	expiresAt time.Time
}

type application struct {
	// Keep a request's authorization checks and its state changes under the same lock.
	mu          sync.Mutex
	store       *store
	sessions    map[string]session
	dummyDigest string
}

type response struct {
	status int
	body   any
	cookie *http.Cookie
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "4010"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 0 || number > 65535 {
		return fmt.Errorf("PORT must be an integer between 0 and 65535")
	}

	dataFile := os.Getenv("ADMIN_DATA_FILE")
	if dataFile == "" {
		dataFile = filepath.Join("backend", ".data", "state.json")
	}
	data, err := openStore(dataFile)
	if err != nil {
		return fmt.Errorf("open mock data: %w", err)
	}
	dummyDigest, err := passwordHash(newToken())
	if err != nil {
		return fmt.Errorf("initialize password verification: %w", err)
	}

	app := &application{store: data, sessions: make(map[string]session), dummyDigest: dummyDigest}
	server := &http.Server{
		Handler:           app,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(number)))
	if err != nil {
		return err
	}
	log.Printf("Mock API http://%s/api", listener.Addr())

	shutdown, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-shutdown.Done():
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		return server.Shutdown(ctx)
	}
}

func (app *application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	input, err := readInput(w, r)
	if err == nil {
		var reply response
		reply, err = app.route(r, input)
		if err == nil {
			if reply.cookie != nil {
				http.SetCookie(w, reply.cookie)
			}
			writeJSON(w, reply.status, reply.body)
			return
		}
	}

	var clientError *apiError
	if errors.As(err, &clientError) {
		writeJSON(w, clientError.status, map[string]string{"message": clientError.message})
		return
	}
	log.Printf("request failed: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "服务暂时不可用，请稍后重试"})
}

func readInput(w http.ResponseWriter, r *http.Request) (map[string]any, error) {
	method := r.Method
	if (method != http.MethodPost && method != http.MethodPut && method != http.MethodPatch) ||
		r.URL.EscapedPath() == "/api/logout" {
		return nil, nil
	}
	contentType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	if !strings.EqualFold(strings.TrimSpace(contentType), "application/json") {
		return nil, &apiError{status: http.StatusUnsupportedMediaType, message: "请发送 JSON 格式的请求"}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxInputBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, &apiError{status: http.StatusRequestEntityTooLarge, message: "请求内容过大"}
		}
		return nil, &apiError{status: http.StatusBadRequest, message: "读取请求失败"}
	}
	var input map[string]any
	if err := json.Unmarshal(body, &input); err != nil || input == nil {
		return nil, &apiError{status: http.StatusBadRequest, message: "请求 JSON 格式错误"}
	}
	return input, nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(body)
	}
}

func ok(body any) response {
	return response{status: http.StatusOK, body: body}
}

func tokenOf(r *http.Request) string {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func newToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return base64.RawURLEncoding.EncodeToString(bytes)
}

func sessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

func jsStringLength(value string) int {
	size := 0
	for _, character := range value {
		size += utf16.RuneLen(character)
	}
	return size
}

func (app *application) lookupAccess(data *state, token string) *access {
	current, exists := app.sessions[token]
	if !exists {
		return nil
	}
	if current.expiresAt.After(time.Now()) {
		for _, entry := range data.Admins {
			if entry.ID == current.userID && entry.Status == "enabled" {
				return accessFor(data, entry)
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

func (app *application) login(r *http.Request, input map[string]any) (response, error) {
	username, usernameOK := input["username"].(string)
	password, passwordOK := input["password"].(string)
	if !usernameOK || jsStringLength(username) > 40 || !passwordOK || jsStringLength(password) > 128 {
		return response{}, &apiError{status: http.StatusUnauthorized, message: "账号或密码错误"}
	}

	index := -1
	digest := app.dummyDigest
	data := app.store.data
	username = strings.ToLower(strings.TrimSpace(username))
	for i, entry := range data.Admins {
		if entry.Username == username {
			index, digest = i, entry.PasswordDigest
			break
		}
	}
	if !checkPassword(password, digest) || index < 0 || data.Admins[index].Status != "enabled" {
		return response{}, &apiError{status: http.StatusUnauthorized, message: "账号或密码错误，或账号已停用"}
	}

	if err := app.store.transact(func(next *state) error {
		entry := &next.Admins[index]
		now := timestamp()
		entry.LastLoginAt = &now
		recordAudit(next, *entry, "登录", "管理员", entry.Name, "登录管理后台")
		return nil
	}); err != nil {
		return response{}, err
	}

	token := newToken()
	now := time.Now()
	delete(app.sessions, tokenOf(r))
	for existing, current := range app.sessions {
		if !current.expiresAt.After(now) {
			delete(app.sessions, existing)
		}
	}
	data = app.store.data
	entry := data.Admins[index]
	app.sessions[token] = session{userID: entry.ID, expiresAt: now.Add(sessionLifetime)}
	reply := ok(sessionView(data, accessFor(data, entry)))
	reply.cookie = sessionCookie(token, int(sessionLifetime/time.Second))
	return reply, nil
}

func requireKey(current *access, key string) error {
	if !current.keys[key] {
		return &apiError{status: http.StatusForbidden, message: "你没有执行此操作的权限"}
	}
	return nil
}

func operationFor(method, resource, id, subresource string) string {
	switch {
	case id == "" && method == http.MethodPost:
		return "create"
	case id == "":
		return ""
	case subresource == "" && method == http.MethodPut:
		return "update"
	case subresource == "" && method == http.MethodDelete:
		return "delete"
	case subresource == "status" && method == http.MethodPatch:
		return "toggle"
	case resource == "admins" && subresource == "roles" && method == http.MethodPut:
		return "assign"
	case resource == "roles" && subresource == "permissions" && method == http.MethodPut:
		return "grant"
	default:
		return ""
	}
}

func (app *application) route(r *http.Request, input map[string]any) (response, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	path := r.URL.EscapedPath()
	method := r.Method
	if path == "/api/login" && method == http.MethodPost {
		return app.login(r, input)
	}
	if path == "/api/logout" && method == http.MethodPost {
		delete(app.sessions, tokenOf(r))
		return response{status: http.StatusNoContent, cookie: sessionCookie("", -1)}, nil
	}

	data := app.store.data
	current := app.lookupAccess(data, tokenOf(r))
	if path == "/api/session" && method == http.MethodGet {
		return ok(sessionView(data, current)), nil
	}
	if current == nil {
		return response{}, &apiError{status: http.StatusUnauthorized, message: "请先登录管理后台"}
	}
	if method == http.MethodGet {
		switch path {
		case "/api/options":
			return ok(optionsFor(data, current)), nil
		case "/api/dashboard":
			if err := requireKey(current, "dashboard.read"); err != nil {
				return response{}, err
			}
			return ok(dashboard(data, current)), nil
		case "/api/audit":
			if err := requireKey(current, "audit.read"); err != nil {
				return response{}, err
			}
			return ok(data.Audit), nil
		}
	}

	route := resourceRoute.FindStringSubmatch(path)
	if len(route) > 0 {
		resource, id, subresource := route[1], route[2], route[3]
		if id == "" && method == http.MethodGet {
			if err := requireKey(current, resource+".read"); err != nil {
				return response{}, err
			}
			return ok(listResource(data, current, resource)), nil
		}
		operation := operationFor(method, resource, id, subresource)
		if operation != "" {
			if err := requireKey(current, resource+"."+operation); err != nil {
				return response{}, err
			}
			return app.mutate(current, resource, operation, id, input)
		}
	}
	return response{}, &apiError{status: http.StatusNotFound, message: "接口不存在"}
}

func dashboard(data *state, current *access) any {
	counts := make(map[string]int)
	for resource, count := range map[string]int{
		"admins": len(data.Admins), "roles": len(data.Roles),
		"modules": len(data.Modules), "menus": len(data.Menus),
	} {
		if current.keys[resource+".read"] {
			counts[resource] = count
		}
	}
	activities := []auditEntry{}
	if current.keys["audit.read"] {
		activities = data.Audit[:min(8, len(data.Audit))]
	}
	return map[string]any{"counts": counts, "activities": activities}
}

func (app *application) mutate(current *access, resource, operation, id string, input map[string]any) (response, error) {
	var result any
	if err := app.store.transact(func(next *state) error {
		var err error
		result, err = mutateResource(next, current, resource, operation, id, input)
		return err
	}); err != nil {
		return response{}, err
	}

	if resource == "admins" && id != "" {
		password, _ := input["password"].(string)
		if operation == "delete" || (operation == "toggle" && input["status"] == "disabled") ||
			(operation == "update" && password != "") {
			app.revokeSessions(id)
		}
	}
	switch operation {
	case "delete":
		return response{status: http.StatusNoContent}, nil
	case "create":
		return response{status: http.StatusCreated, body: result}, nil
	default:
		return ok(result), nil
	}
}
