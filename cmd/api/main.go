package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/config"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/httpapi"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
)

func main() {
	logger := log.New(os.Stdout, "api ", log.LstdFlags|log.Lmsgprefix)
	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("configuration: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tasks, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal(err)
	}
	defer tasks.Close()
	tasksQueue := queue.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.QueueName)
	defer tasksQueue.Close()
	if err := tasksQueue.Ping(ctx); err != nil {
		logger.Fatalf("connect to Redis: %v", err)
	}
	server := &http.Server{
		Addr: ":" + cfg.APIPort,
		Handler: httpapi.NewHandlerWithConfig(
			tasks, tasksQueue, logger,
			int(cfg.TaskDefaultTimeout/time.Second),
			cfg.CORSAllowedOrigins,
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		logger.Printf("listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("HTTP server: %v", err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Printf("graceful shutdown: %v", err)
	}
	logger.Print("stopped")
}
