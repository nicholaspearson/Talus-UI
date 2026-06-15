// Command talos-ui serves a web UI for managing Talos Linux clusters.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nickpearson/talos-ui/internal/api"
	"github.com/nickpearson/talos-ui/internal/auth"
	"github.com/nickpearson/talos-ui/internal/store"
	"github.com/nickpearson/talos-ui/internal/talos"
	"github.com/nickpearson/talos-ui/web"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	dataDir := env("TALOS_UI_DATA_DIR", defaultDataDir())
	st, err := store.New(dataDir, os.Getenv("TALOSCONFIG"))
	if err != nil {
		log.Error("opening store", slog.Any("err", err))
		os.Exit(1)
	}
	defer st.Close()

	am, err := auth.NewFromEnv(log)
	if err != nil {
		log.Error("configuring auth", slog.Any("err", err))
		os.Exit(1)
	}

	var client talos.Client
	mock := env("MOCK_MODE", "false") == "true"
	if mock {
		log.Warn("MOCK_MODE enabled: serving fixture data, no cluster connection")
		client = talos.NewMock()
	} else {
		real := talos.NewReal(st)
		defer real.Close()
		client = real
	}

	handler := api.New(client, st, am, log, web.Dist()).Handler()

	listen := env("TALOS_UI_LISTEN", ":8080")
	srv := &http.Server{
		Addr:              listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("talos-ui listening", slog.String("addr", listen), slog.Bool("mock", mock), slog.String("dataDir", dataDir))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server failed", slog.Any("err", err))
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func defaultDataDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".talos-ui")
	}
	return "./data"
}
