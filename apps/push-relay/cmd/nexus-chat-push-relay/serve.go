package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relayconfig"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydb"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relayhttp"
)

const (
	shutdownTimeout = 8 * time.Second
	// pruneInterval is how often unused handles are cleaned up.
	pruneInterval = time.Hour
)

// run serves the relay until ctx is cancelled.
func run(ctx context.Context, getenv relayconfig.Getenv, logOutput io.Writer) error {
	config, err := relayconfig.Load(getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(logOutput, &slog.HandlerOptions{Level: config.LogLevel}))
	pool, err := relaydb.Open(ctx, config.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := relaydb.Migrate(ctx, pool, logger); err != nil {
		return err
	}
	// The FCM token source outlives this call, so it is given its own
	// background context rather than ctx.
	senders, err := buildSenders(config, clock.System{}) //nolint:contextcheck // see above
	if err != nil {
		return err
	}
	box, err := loadTokenBox(config.TokenKeyFile)
	if err != nil {
		return err
	}
	registry := instances.NewRegistry(pool, instances.NewWellKnown(), clock.System{})
	handleService := handles.NewService(handles.Dependencies{
		Pool: pool, Instances: registry, Box: box, Apps: config.Apps, Clock: clock.System{},
	})
	deliverer := delivery.NewService(delivery.Dependencies{
		Handles: handleService, Senders: senders, Clock: clock.System{}, Logger: logger,
	})
	// The pruner stops when ctx is cancelled, before run returns.
	go prune(ctx, handleService, logger)
	handler := relayhttp.New(relayhttp.Dependencies{
		Registry: registry, Handles: handleService, Deliverer: deliverer,
		Clock: clock.System{}, Logger: logger, ClientIPHeader: config.ClientIPHeader,
	})
	return listenAndServe(ctx, config.Port, handler, logger)
}

func listenAndServe(ctx context.Context, port int, handler http.Handler, logger *slog.Logger) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", net.JoinHostPort("", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("listening on port %d: %w", port, err)
	}
	logger.InfoContext(ctx, "serving HTTP", slog.String("address", listener.Addr().String()))
	return serve(ctx, server, listener)
}

func serve(ctx context.Context, server *http.Server, listener net.Listener) error {
	serveErrors := make(chan error, 1)
	// Ends when Serve returns: after Shutdown below, or if the listener fails.
	go func() { serveErrors <- server.Serve(listener) }()

	select {
	case err := <-serveErrors:
		return fmt.Errorf("serving HTTP: %w", err)
	case <-ctx.Done():
	}
	shutdownContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		return fmt.Errorf("shutting down: %w", err)
	}
	if err := <-serveErrors; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serving HTTP: %w", err)
	}
	return nil
}

// pruner is the part of handles.Service the cleanup needs.
type pruner interface {
	Prune(ctx context.Context) (int64, error)
}

// prune deletes unused handles now and then every pruneInterval until ctx
// is cancelled (docs/push-notifications.md §2.6).
func prune(ctx context.Context, handleService pruner, logger *slog.Logger) {
	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()
	for {
		deleted, err := handleService.Prune(ctx)
		if err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "pruning unused handles", slog.String("error", err.Error()))
		} else if deleted > 0 {
			logger.InfoContext(ctx, "pruned unused handles", slog.Int64("count", deleted))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
