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
	"path/filepath"
	"syscall"
	"time"

	"versus/internal/api"
	"versus/internal/sources"
	"versus/internal/store"
	"versus/internal/trends"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	port := envOr("PORT", "8787")
	dir := envOr("DATA_DIR", "data") // votes, sources and trends; relative to backend/
	demo := os.Getenv("DEMO") == "1"

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var st *store.Store
	var err error
	// Not sources.json: older commits track that name, so switching to one would overwrite the user's list.
	cfg := filepath.Join(dir, "my-sources.json")
	if demo {
		cfg = filepath.Join(dir, "demo-sources.json")
		sources.RegisterSample()
		st = store.NewDemo(time.Now())
	} else if st, err = store.New(time.Now().UTC(), filepath.Join(dir, "votes.jsonl")); err != nil {
		log.Fatalf("votes: %v", err)
	}
	mgr, err := sources.NewManager(st, cfg)
	if err != nil {
		log.Fatalf("sources: %v", err)
	}
	mux := http.NewServeMux()
	api.New(st, demo).Register(mux)
	mgr.RegisterRoutes(mux)
	tr := trends.New(filepath.Join(dir, "trends.json"))
	tr.RegisterRoutes(mux)

	ln, err := net.Listen("tcp", "127.0.0.1:"+port) // this computer only: there is no login
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	if demo {
		go st.RunSimulator(ctx)
	} else {
		go st.Run(ctx)
	}
	go mgr.Start(ctx)
	go tr.Start(ctx)

	srv := &http.Server{
		Handler:           api.WithMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	log.Printf("Versus API on http://localhost:%s (demo: %v)", port, demo)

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
