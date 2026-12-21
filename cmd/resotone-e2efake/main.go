// Command resotone-e2efake runs the stand-ins of the browser tests: a mail
// sink, an OpenID Connect provider and a control endpoint (internal/e2efake).
// scripts/e2e-stack.sh starts it; nothing else should.
//
//	E2EFAKE_SMTP_ADDR   where the mail sink listens      (127.0.0.1:2525)
//	E2EFAKE_HTTP_ADDR   mail, control and OIDC over HTTP  (127.0.0.1:5560)
//	E2EFAKE_ISSUER      the provider's issuer URL         (http://<HTTP_ADDR>)
//	E2EFAKE_CLIENT_ID   the editor's client id            (resotone-studio)
//	E2EFAKE_AUDIENCE    the API's audience                (resotone-api)
//	E2EFAKE_REDIRECT_URIS  addresses registered for the client, comma-separated
//	E2EFAKE_DATABASE_URL  schema owner's connection, for /control (optional)
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/e2efake"
)

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("e2efake_failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpAddr := env("E2EFAKE_HTTP_ADDR", "127.0.0.1:5560")
	provider, err := e2efake.NewProvider(env("E2EFAKE_ISSUER", "http://"+httpAddr),
		env("E2EFAKE_CLIENT_ID", "resotone-studio"), env("E2EFAKE_AUDIENCE", "resotone-api"),
		strings.Split(os.Getenv("E2EFAKE_REDIRECT_URIS"), ",")...)
	if err != nil {
		return err
	}
	box := e2efake.NewMailbox()
	mux := http.NewServeMux()
	mux.Handle("/mail", box)
	mux.Handle("/", provider.Handler())
	if dsn := os.Getenv("E2EFAKE_DATABASE_URL"); dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return err
		}
		defer pool.Close()
		mux.Handle("/control/", (&e2efake.Control{DB: e2efake.PoolAger{Pool: pool}}).Handler())
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	smtpL, err := net.Listen("tcp", env("E2EFAKE_SMTP_ADDR", "127.0.0.1:2525"))
	if err != nil {
		return err
	}
	go func() {
		if err := (&e2efake.SMTPSink{Box: box, Logger: logger}).Serve(ctx, smtpL); err != nil {
			logger.Error("e2efake_smtp_failed", "err", err)
		}
	}()

	srv := &http.Server{Addr: httpAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	logger.Info("e2efake_listening", "http", httpAddr, "smtp", smtpL.Addr().String())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
