package main

import (
	"context"
	"errors"
	app "github.com/wyw14/cry034/internal/application/migration"
	"github.com/wyw14/cry034/internal/config"
	"github.com/wyw14/cry034/internal/middleware"
	"github.com/wyw14/cry034/internal/repository/memory"
	transport "github.com/wyw14/cry034/internal/transport/http"
	"go.uber.org/zap"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg := config.Load()
	logger, _ := zap.NewProduction()
	defer logger.Sync()
	service := app.NewService(memory.NewStore(), app.RealClock{}, logger)
	router := transport.NewRouter(service, logger)
	router.Use(middleware.Secure())
	server := &http.Server{Addr: cfg.HTTPAddr, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen", zap.Error(err))
		}
	}()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdown)
}
