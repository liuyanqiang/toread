package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Bound password verification work per instance and per account. The map is reset each minute.
type loginLimiter struct {
	mu     sync.Mutex
	until  time.Time
	total  int
	byUser map[string]int
}

func newLimiter() *loginLimiter { return &loginLimiter{} }

func (l *loginLimiter) allow(input map[string]any) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !now.Before(l.until) {
		l.until = now.Add(time.Minute)
		l.total = 0
		l.byUser = make(map[string]int)
	}
	user, _ := input["username"].(string)
	key := strings.ToLower(strings.TrimSpace(user))
	if len(key) > 160 || l.total >= 120 || l.byUser[key] >= 10 {
		return false
	}
	l.total++
	l.byUser[key]++
	return true
}

func siteHandler(app *application) http.Handler {
	root := os.Getenv("STATIC_DIR")
	if root == "" {
		root = "frontend/dist"
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", app)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := app.db.PingContext(r.Context()); err != nil {
			http.Error(w, "unavailable", 503)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir(filepath.Join(root, "assets")))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		http.ServeFile(w, r, filepath.Join(root, "index.html"))
	})
	return mux
}
