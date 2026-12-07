// Command bounting-api serves the Bount.ing API and imports the missions.
//
// Environment:
//
//	DATABASE_URL            PostgreSQL connection string (required)
//	BOUNTING_SECRET         hex, at least 32 bytes: HMAC key for sign-in codes (required)
//	BOUNTING_ADDR           listen address (default 127.0.0.1:8091)
//	BOUNTING_COOKIE_SECURE  "1" in production (HTTPS)
//	BOUNTING_RESEND_KEY     Resend API key; sends the sign-in codes
//	BOUNTING_MAIL_FROM      sender, e.g. "Bount.ing <login@bount.ing>"
//	BOUNTING_MAIL           "log" writes codes to the log instead (development only)
//	BOUNTING_IMPORT_EVERY   import interval (default 1h; "0" turns the importer off)
//	BOUNTING_MIRROR         base URL of the mirror (default: bounty-targets-data on GitHub)
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bount-ing/Bount.ing/api/internal/httpapi"
	"github.com/Bount-ing/Bount.ing/api/internal/importer"
	"github.com/Bount-ing/Bount.ing/api/internal/mail"
	"github.com/Bount-ing/Bount.ing/api/internal/sources"
	"github.com/Bount-ing/Bount.ing/api/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	secret, err := hex.DecodeString(os.Getenv("BOUNTING_SECRET"))
	if err != nil || len(secret) < 32 {
		return errors.New("BOUNTING_SECRET must be hex, at least 32 bytes")
	}
	addr := os.Getenv("BOUNTING_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8091"
	}
	every := time.Hour
	if v := os.Getenv("BOUNTING_IMPORT_EVERY"); v != "" {
		if every, err = time.ParseDuration(v); err != nil || every < 0 {
			return errors.New("BOUNTING_IMPORT_EVERY must be a duration such as 1h, or 0")
		}
	}

	var sender mail.Sender
	switch {
	case os.Getenv("BOUNTING_RESEND_KEY") != "":
		from := os.Getenv("BOUNTING_MAIL_FROM")
		if from == "" {
			return errors.New("BOUNTING_MAIL_FROM is required with BOUNTING_RESEND_KEY")
		}
		sender = mail.Resend{APIKey: os.Getenv("BOUNTING_RESEND_KEY"), From: from}
	case os.Getenv("BOUNTING_MAIL") == "log":
		log.Warn("development mailer: sign-in codes go to the log, not to inboxes")
		sender = mail.Log{Logger: log}
	default:
		log.Warn("no mailer configured: sign-in is unavailable")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}

	if every > 0 {
		im := importer.Importer{Store: st, Fetcher: sources.Fetcher{Mirror: os.Getenv("BOUNTING_MIRROR")},
			Sources: sources.All, Log: log}
		go im.Loop(ctx, every)
	}

	srv := &http.Server{
		Addr: addr,
		Handler: httpapi.New(st, sender, log, httpapi.Options{
			Secret: secret, CookieSecure: os.Getenv("BOUNTING_COOKIE_SECURE") == "1",
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", addr)
	select {
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(sctx)
	case err := <-errc:
		return err
	}
}
