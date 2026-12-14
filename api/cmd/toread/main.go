package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/liuyanqiang/toread/api/internal/config"
	"github.com/liuyanqiang/toread/api/internal/domain"
	"github.com/liuyanqiang/toread/api/internal/httpapi"
	"github.com/liuyanqiang/toread/api/internal/repository/mysql"
	"github.com/liuyanqiang/toread/api/internal/service"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	initDB := flag.Bool("init-db", false, "initialize MySQL tables and the first administrator once")
	schema := flag.String("schema", "database/schema.sql", "schema path for -init-db")
	env := flag.String("env", "test", "runtime environment: test or prod")
	dir := flag.String("config-dir", "configs", "directory containing test.yml or prod.yml")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected positional argument, select the environment with -env test or -env prod")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "4010"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 0 || number > 65535 {
		return fmt.Errorf("PORT must be an integer between 0 and 65535")
	}

	cfg, err := config.Load(*dir, *env)
	if err != nil {
		return fmt.Errorf("load %s configuration: %w", *env, err)
	}
	var seed func() (*domain.State, error)
	if *initDB {
		seed = func() (*domain.State, error) {
			return service.SeedState(os.Getenv("ADMIN_INITIAL_PASSWORD"))
		}
	}
	data, err := mysql.Open(cfg.MySQL, *schema, seed)
	if err != nil {
		return fmt.Errorf("open data store: %w", err)
	}
	defer data.Close()
	log.Printf("MySQL ready (%s)", cfg.Environment)
	if *initDB {
		return nil
	}
	gin.SetMode(gin.ReleaseMode)
	app, err := httpapi.New(data, cfg.CredentialKey)
	if err != nil {
		return err
	}
	return serve(app, number)
}

func serve(app http.Handler, number int) error {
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
	log.Printf("API http://%s/api", listener.Addr())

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
