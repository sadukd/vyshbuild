package bootstrap

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
	"vyshbuild/store/internal/application"
	"vyshbuild/store/internal/config"
	httpdelivery "vyshbuild/store/internal/delivery/http"
	"vyshbuild/store/internal/infrastructure/filesystem"
	"vyshbuild/store/internal/infrastructure/postgres"
)

func Options() fx.Option {
	return fx.Options(
		fx.Provide(config.Load, openDatabase, newFileStorage, postgres.NewRepository, newApplication, newHTTPHandler, newHTTPServer),
		fx.Invoke(func(*http.Server) {}),
	)
}

func openDatabase(lifecycle fx.Lifecycle, cfg config.Config) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to store database: %w", err)
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error {
		pool.Close()
		return nil
	}})
	return pool, nil
}

func newFileStorage(cfg config.Config) (*filesystem.Local, error) {
	return filesystem.NewLocal(cfg.StoragePath)
}

func newApplication(repo *postgres.Repository, files *filesystem.Local, cfg config.Config) (*application.Service, error) {
	return application.NewService(repo, files, cfg.MaxUpload)
}

func newHTTPHandler(service *application.Service, cfg config.Config) http.Handler {
	return httpdelivery.NewHandler(service, cfg.MaxUpload)
}

func newHTTPServer(lifecycle fx.Lifecycle, cfg config.Config, handler http.Handler) *http.Server {
	server := &http.Server{
		Addr: cfg.Address(), Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	var listener net.Listener
	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			opened, err := net.Listen("tcp", server.Addr)
			if err != nil {
				return fmt.Errorf("listen store HTTP: %w", err)
			}
			listener = opened
			go func() {
				if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
					log.Printf("store HTTP server stopped: %v", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error { return server.Shutdown(ctx) },
	})
	return server
}
