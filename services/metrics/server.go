package metrics

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Path is where the listener serves the registry.
const Path = "/metrics"

// Listen serves reg at Path on addr, on a server of its own (D-38): nothing else is routed there
// and nothing routes there from outside. It returns once the address is bound; the server runs
// until ctx ends.
func Listen(ctx context.Context, addr string, reg *Registry) (net.Addr, error) {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle(Path, reg.Handler())
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "metrics listener stopped", "error", err)
		}
	}()
	go func() {
		<-ctx.Done()
		_ = srv.Close() // the process is ending; nothing waits on a scrape
	}()
	return ln.Addr(), nil
}
