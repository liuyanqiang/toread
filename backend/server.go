package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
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
	"regexp"
	"strconv"
	"strings"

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

type application struct {
	db          *sql.DB
	store       *store
	dummyDigest string
	limiter     *loginLimiter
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

	db, err := openDatabase()
	if err != nil {
		return err
	}
	defer db.Close()
	dummyDigest, err := passwordHash(newToken())
	if err != nil {
		return fmt.Errorf("initialize password verification: %w", err)
	}

	app := &application{db: db, limiter: newLimiter(), dummyDigest: dummyDigest}
	server := &http.Server{
		Handler:           siteHandler(app),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	host := os.Getenv("LISTEN_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(number)))
	if err != nil {
		return err
	}
	log.Printf("Listening on %s", listener.Addr())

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
		reply, err = app.handle(r, input)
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
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

func jsStringLength(value string) int {
	size := 0
	for _, character := range value {
		size += utf16.RuneLen(character)
	}
	return size
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (app *application) lookupAccess(data *state, token string) (*access, error) {
	if token == "" {
		return nil, nil
	}
	var userID string
	err := app.store.tx.QueryRow("SELECT user_id FROM console_session WHERE token_hash=? AND expires_at > UTC_TIMESTAMP()", tokenHash(token)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range data.Admins {
		if entry.ID == userID && entry.Status == "enabled" {
			return accessFor(data, entry), nil
		}
	}
	return nil, nil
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
	if _, err := app.store.tx.Exec("DELETE FROM console_session WHERE token_hash=? OR expires_at<=UTC_TIMESTAMP()", tokenHash(tokenOf(r))); err != nil {
		return response{}, err
	}
	data = app.store.data
	entry := data.Admins[index]
	if _, err := app.store.tx.Exec("INSERT INTO console_session(token_hash,user_id,expires_at) VALUES(?,?,DATE_ADD(UTC_TIMESTAMP(), INTERVAL 8 HOUR))", tokenHash(token), entry.ID); err != nil {
		return response{}, err
	}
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

	path := r.URL.EscapedPath()
	method := r.Method
	if path == "/api/login" && method == http.MethodPost {
		return app.login(r, input)
	}
	if path == "/api/logout" && method == http.MethodPost {
		if _, err := app.store.tx.Exec("DELETE FROM console_session WHERE token_hash=?", tokenHash(tokenOf(r))); err != nil {
			return response{}, err
		}
		return response{status: http.StatusNoContent, cookie: sessionCookie("", -1)}, nil
	}

	data := app.store.data
	current, err := app.lookupAccess(data, tokenOf(r))
	if err != nil {
		return response{}, err
	}
	if path == "/api/session" && method == http.MethodGet {
		return ok(sessionView(data, current)), nil
	}
	if current == nil {
		return response{}, &apiError{status: http.StatusUnauthorized, message: "请先登录管理后台"}
	}
	if path == "/api/password" && method == http.MethodPost {
		return app.changePassword(current.user, input)
	}
	if method == http.MethodGet {
		switch path {
		case "/api/options":
			return ok(optionsFor(data, current)), nil
		case "/api/dashboard":
			if err := requireKey(current, "dashboard.read"); err != nil {
				return response{}, err
			}
			if current.keys["audit.read"] {
				data.Audit, err = app.store.audit(8)
				if err != nil {
					return response{}, err
				}
			}
			return ok(dashboard(data, current)), nil
		case "/api/audit":
			if err := requireKey(current, "audit.read"); err != nil {
				return response{}, err
			}
			entries, err := app.store.audit(1000)
			return ok(entries), err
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
			if _, err := app.store.tx.Exec("DELETE FROM console_session WHERE user_id=?", id); err != nil {
				return response{}, err
			}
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

func (app *application) changePassword(user admin, input map[string]any) (response, error) {
	old, _ := input["current"].(string)
	next, _ := input["password"].(string)
	if jsStringLength(old) > 128 || jsStringLength(next) < 16 || jsStringLength(next) > 128 || next == old {
		return response{}, invalidResource("请输入不同于原密码的 16 至 128 位新密码")
	}
	if !app.limiter.allow(map[string]any{"username": user.Username}) {
		return response{}, &apiError{http.StatusTooManyRequests, "尝试过多，请稍后再试"}
	}
	if !checkPassword(old, user.PasswordDigest) {
		return response{}, resourceForbidden("当前密码错误")
	}
	digest, err := passwordHash(next)
	if err != nil {
		return response{}, err
	}
	err = app.store.transact(func(s *state) error {
		for i := range s.Admins {
			if s.Admins[i].ID == user.ID {
				s.Admins[i].PasswordDigest = digest
				break
			}
		}
		recordAudit(s, user, "修改密码", "管理员", user.Name, "本人修改登录密码")
		return nil
	})
	if err != nil {
		return response{}, err
	}
	if _, err = app.store.tx.Exec("DELETE FROM console_session WHERE user_id=?", user.ID); err != nil {
		return response{}, err
	}
	return response{status: http.StatusNoContent, cookie: sessionCookie("", -1)}, nil
}
