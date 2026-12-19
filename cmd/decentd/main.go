// decentd is the single-binary server: shot ingest API + embedded UI.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/carlos-sarmiento/decentview/internal/server"
	"github.com/carlos-sarmiento/decentview/internal/store"
	"github.com/carlos-sarmiento/decentview/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	addr := envOr("DECENT_ADDR", ":8080")
	dbPath := envOr("DECENT_DB", "decent.db")

	// Required: the host names this server is reached by (comma-separated,
	// "*" for any). IP-literal hosts and localhost are always accepted.
	hosts, err := server.ParseAllowedHosts(os.Getenv("DECENT_ALLOWED_HOSTS"))
	if err != nil {
		logger.Error("DECENT_ALLOWED_HOSTS must list the host names this server is reached by (comma-separated, or * for any)", "err", err)
		os.Exit(1)
	}

	st, err := store.Open(dbPath)
	if err != nil {
		logger.Error("opening database", "path", dbPath, "err", err)
		os.Exit(1)
	}
	defer st.Close()

	var frontend fs.FS
	if sub, err := fs.Sub(web.Dist, "dist"); err == nil {
		if _, err := fs.Stat(sub, "index.html"); err == nil {
			frontend = sub
		}
	}
	if frontend == nil {
		logger.Warn("no embedded frontend found; serving API only")
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(st, logger, frontend, hosts),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("listening", "addr", addr, "db", dbPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("shutdown", "err", err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
