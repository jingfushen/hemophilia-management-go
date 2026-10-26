// Command server starts the Go API/static platform. Feature routes are added
// by passing registrars to server.NewWithDB as the migration progresses.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	// Embed the IANA time-zone database so APP_TIME_ZONE works on Windows and
	// in minimal Linux images that do not ship tzdata.
	_ "time/tzdata"

	"hemophilia-go/internal/admin"
	"hemophilia-go/internal/ai"
	"hemophilia-go/internal/apptime"
	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/config"
	"hemophilia-go/internal/database"
	"hemophilia-go/internal/dicom"
	"hemophilia-go/internal/injections"
	"hemophilia-go/internal/messages"
	"hemophilia-go/internal/server"
)

// minAuthSecretLength is a deliberately low floor: the point is to reject an
// empty or trivially short signing key before the server accepts requests, not
// to cap the length of a properly random secret.
const minAuthSecretLength = 16

func main() {
	if err := run(); err != nil {
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if err := apptime.Configure(cfg.AppTimeZone); err != nil {
		return err
	}
	// Keep the process-wide local zone aligned with the application zone so
	// incidental time.Now().Format(...) calls cannot disagree with the
	// database and the explicit apptime formatting sites.
	time.Local = apptime.Location()
	if strings.TrimSpace(cfg.AuthSecret) == "" || len(cfg.AuthSecret) < minAuthSecretLength {
		return fmt.Errorf("AUTH_SECRET must be set to a random value of at least %d characters", minAuthSecretLength)
	}
	if err := os.MkdirAll(cfg.UploadRoot, 0o750); err != nil {
		return fmt.Errorf("create upload root: %w", err)
	}

	logger := log.New(os.Stdout, "hemophilia-go ", log.LstdFlags)
	logger.Printf("application time zone: %s (%s)", apptime.Name(), apptime.OffsetString())
	var db *sql.DB
	if cfg.DBDSN != "" {
		pingCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		opened, openErr := database.OpenWithConfig(pingCtx, cfg)
		cancel()
		if openErr != nil {
			return openErr
		}
		db = opened
		defer db.Close()
	} else {
		logger.Printf("DB_DSN is empty; starting without a database")
	}

	tokens := auth.NewTokenManager(cfg.AuthSecret, cfg.AuthTTL)
	app := server.NewWithOptions(cfg, server.Options{
		DB:         db,
		Logger:     logger,
		Registrars: featureRegistrars(db, tokens, cfg),
	})

	// The body of a DICOM upload is bounded by MAX_BYTES, but reading that
	// many bytes over a slow link can legitimately take longer than the
	// ordinary API read timeout. Never configure a read timeout shorter than
	// the documented upload processing timeout.
	readTimeout := cfg.ReadTimeout
	if cfg.UploadTimeout > readTimeout {
		readTimeout = cfg.UploadTimeout
	}
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           app,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() {
		logger.Printf("listening on %s", cfg.HTTPAddr)
		serverErr <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}
		return nil
	}
}

// featureRegistrars is the only place where the command wires feature
// modules together. Platform packages do not import features, and each
// feature receives the same database/token/config instances.
func featureRegistrars(db *sql.DB, tokens *auth.TokenManager, cfg config.Config) []server.Registrar {
	return []server.Registrar{
		server.RegistrarFunc(func(mux *http.ServeMux) {
			auth.Register(mux, db, tokens)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			messages.Register(mux, db, tokens)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			injections.Register(mux, db, tokens)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			dicom.Register(mux, db, tokens, cfg.UploadRoot, cfg.UploadMaxBytes, cfg.UploadTimeout)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			ai.Register(mux, db, tokens, cfg)
		}),
		server.RegistrarFunc(func(mux *http.ServeMux) {
			admin.Register(mux, db, tokens)
		}),
	}
}
