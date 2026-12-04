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

	"calendar-backend/internal/api"
	"calendar-backend/internal/config"
	"calendar-backend/internal/db"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags)
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatalf("БД: %v", err)
	}
	defer pool.Close()

	if len(os.Args) > 2 && os.Args[1] == "migrate" {
		if err := db.Migrate(ctx, pool, os.Args[2]); err != nil {
			logger.Fatalf("миграции: %v", err)
		}
		logger.Printf("миграции (%s) выполнены", os.Args[2])
		return
	}

	if err := db.Migrate(ctx, pool, "up"); err != nil {
		logger.Fatalf("миграции: %v", err)
	}
	if err := db.Seed(ctx, pool, cfg); err != nil {
		logger.Fatalf("начальные данные: %v", err)
	}

	srv := api.NewServer(pool, cfg, logger)
	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      10 * time.Minute, 
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	logger.Printf("API слушает :%s (Swagger: /docs, ReDoc: /redoc)", cfg.Port)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatalf("сервер: %v", err)
	}
}
