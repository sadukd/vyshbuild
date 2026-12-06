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
	"vyshbuild/build/internal/application"
	"vyshbuild/build/internal/config"
	httpdelivery "vyshbuild/build/internal/delivery/http"
	"vyshbuild/build/internal/infrastructure/analyzer"
	"vyshbuild/build/internal/infrastructure/httpclient"
	"vyshbuild/build/internal/infrastructure/postgres"
)

func Options() fx.Option {
	return fx.Options(
		fx.Provide(config.Load, openDatabase, newStoreClient, postgres.NewRepository, newAnalyzer, newApplication, newHTTPHandler, newHTTPServer),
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
		return nil, fmt.Errorf("connect to build database: %w", err)
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error {
		pool.Close()
		return nil
	}})
	return pool, nil
}

func newStoreClient(cfg config.Config) *httpclient.StoreClient {
	return httpclient.NewStoreClient(cfg.StoreURL)
}

func newAnalyzer() analyzer.Adapter { return analyzer.Adapter{} }

func newApplication(repo *postgres.Repository, store *httpclient.StoreClient, analyzerAdapter analyzer.Adapter) (*application.Service, error) {
	return application.NewService(store, analyzerAdapter, repo)
}

func newHTTPHandler(service *application.Service) http.Handler {
	return httpdelivery.NewHandler(service)
}

func newHTTPServer(lifecycle fx.Lifecycle, cfg config.Config, handler http.Handler) *http.Server {
	server := &http.Server{
		Addr: ":" + cfg.HTTPPort, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      40 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	var listener net.Listener
	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			opened, err := net.Listen("tcp", server.Addr)
			if err != nil {
				return fmt.Errorf("listen Build HTTP: %w", err)
			}
			listener = opened
			go func() {
				if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
					log.Printf("Build HTTP server stopped: %v", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error { return server.Shutdown(ctx) },
	})
	return server
}
