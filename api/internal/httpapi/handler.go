package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/security"
	"github.com/liuyanqiang/toread/api/internal/service"
)

const (
	cookieName      = "toread_session"
	sessionLifetime = 8 * time.Hour
	maxInputBytes   = 64 * 1024
)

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
	mu            sync.Mutex
	store         Repository
	sessions      map[string]session
	dummyDigest   string
	credentialKey []byte
}

type response struct {
	status int
	body   any
	cookie *http.Cookie
}

// Repository supplies a consistent snapshot and commits each change atomically.
// The handler serializes all snapshot/authorization/transaction sequences.
type Repository interface {
	Snapshot(context.Context) (*domain.State, error)
	Transact(func(*domain.State) error) error
}

func New(store Repository, credentialKey []byte) (*gin.Engine, error) {
	dummy, err := security.PasswordHash(security.NewToken())
	if err != nil {
		return nil, fmt.Errorf("initialize password verification: %w", err)
	}
	app := &application{
		store: store, sessions: make(map[string]session),
		dummyDigest: dummy, credentialKey: credentialKey,
	}
	return app.router(), nil
}

// Buffer the result, not the network write, inside the authorization lock.
type requestState struct {
	data    *domain.State
	current *service.Access
	input   map[string]any
	reply   response
}

const requestKey = "toread.request"

func request(c *gin.Context) *requestState {
	return c.MustGet(requestKey).(*requestState)
}

func reject(c *gin.Context, err error) {
	_ = c.Error(err)
	c.Abort()
}

func handleRequest(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Type", "application/json; charset=utf-8")

	input, err := readInput(c.Writer, c.Request)
	if err != nil {
		writeError(c, err)
		return
	}
	state := &requestState{input: input}
	c.Set(requestKey, state)
	c.Next()
	if failure := c.Errors.Last(); failure != nil {
		writeError(c, failure.Err)
		return
	}
	reply := state.reply
	if reply.cookie != nil {
		http.SetCookie(c.Writer, reply.cookie)
	}
	if reply.status == http.StatusNoContent {
		c.Status(reply.status)
		return
	}
	c.JSON(reply.status, reply.body)
}

func writeError(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrConflict) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"message": "数据已更新，请刷新后重试"})
		return
	}
	var failure *service.Error
	if errors.As(err, &failure) {
		if status, ok := errorStatus[failure.Kind]; ok {
			c.AbortWithStatusJSON(status, gin.H{"message": failure.Message})
			return
		}
	}
	var clientError *apiError
	if errors.As(err, &clientError) {
		c.AbortWithStatusJSON(clientError.status, gin.H{"message": clientError.message})
		return
	}
	internalError(c, err)
}

// Only log the route template and error type. Requests may contain credentials.
func internalError(c *gin.Context, cause any) {
	log.Printf("API %s failed (%T)", c.FullPath(), cause)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"message": "服务暂时不可用，请稍后重试"})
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

func ok(body any) response {
	return response{status: http.StatusOK, body: body}
}

var errorStatus = map[service.ErrorKind]int{
	service.Invalid:            http.StatusBadRequest,
	service.Unauthorized:       http.StatusUnauthorized,
	service.Forbidden:          http.StatusForbidden,
	service.NotFound:           http.StatusNotFound,
	service.Conflict:           http.StatusConflict,
	service.ServiceUnavailable: http.StatusServiceUnavailable,
}
