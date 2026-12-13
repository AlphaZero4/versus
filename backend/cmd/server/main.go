// Command server runs the Versus API.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"versus/internal/api"
	"versus/internal/sources"
	"versus/internal/store"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	port := envOr("PORT", "8787")
	cfg := envOr("SOURCES_CONFIG", "data/sources.json") // relative to backend/

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st := store.New(time.Now())
	mgr, err := sources.NewManager(st, cfg)
	if err != nil {
		log.Fatalf("sources: %v", err)
	}
	mux := http.NewServeMux()
	api.New(st).Register(mux)
	mgr.RegisterRoutes(mux)

	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	go st.RunSimulator(ctx)
	go mgr.Start(ctx)

	srv := &http.Server{
		Handler:           api.WithMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	log.Printf("Versus API listening on :%s", port)

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server: %v", err)
		}
	case <-ctx.Done():
		log.Println("shutting down")
	}
	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
