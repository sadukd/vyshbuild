package bootstrap

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"go.uber.org/fx"
	"vyshbuild/gateway/internal/application"
	"vyshbuild/gateway/internal/config"
	httpdelivery "vyshbuild/gateway/internal/delivery/http"
	"vyshbuild/gateway/internal/infrastructure/httpclient"
)

func Options() fx.Option {
	return fx.Options(fx.Provide(config.Load, newClients, newSaga, newSummary, newHandler, newServer), fx.Invoke(func(*http.Server) {}))
}

type clients struct {
	store *httpclient.StoreClient
	build *httpclient.BuildClient
}

func newClients(cfg config.Config) clients {
	return clients{store: httpclient.NewStoreClient(cfg.StoreURL), build: httpclient.NewBuildClient(cfg.BuildURL)}
}
func newSaga(deps clients) (*application.SubmissionSaga, error) {
	return application.NewSubmissionSaga(deps.store, deps.build)
}
func newSummary(deps clients) (*application.SummaryService, error) {
	return application.NewSummaryService(deps.store, deps.build)
}
func newHandler(deps clients, saga *application.SubmissionSaga, summary *application.SummaryService) http.Handler {
	return httpdelivery.NewHandler(deps.store, deps.build, saga, summary)
}
func newServer(lifecycle fx.Lifecycle, cfg config.Config, handler http.Handler) *http.Server {
	server := &http.Server{Addr: ":" + cfg.HTTPPort, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second}
	var listener net.Listener
	lifecycle.Append(fx.Hook{
		OnStart: func(context.Context) error {
			opened, err := net.Listen("tcp", server.Addr)
			if err != nil {
				return fmt.Errorf("listen gateway HTTP: %w", err)
			}
			listener = opened
			go func() {
				if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
					log.Printf("gateway HTTP server stopped: %v", err)
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error { return server.Shutdown(ctx) },
	})
	return server
}
