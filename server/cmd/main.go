package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/vlonebara/photomap/db"
	"github.com/vlonebara/photomap/handlers"
	"github.com/vlonebara/photomap/server"
	"github.com/vlonebara/photomap/service"
)

// application entry point
func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

// server startup and shutdown
func run() (runErr error) {
	// listening for Ctrl+C and SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// opening database once and sharing its pool through the store
	connection, err := db.Open("photomap.db")
	if err != nil {
		return err
	}

	store := db.NewStore(connection)

	// closing database after the server has finished its active requests
	defer func() {
		if err := store.DB.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close database: %w", err))
		}
	}()

	// checking connection before starting the HTTP server
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = store.DB.PingContext(pingCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	if err := db.Migrate(ctx, connection); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	log.Print("Database connected")

	// preparing authentication and public update notifications
	auth, err := service.NewAuthService(store, os.Getenv("JWT_SECRET"))
	if err != nil {
		return err
	}

	// configuring the administrator before accepting public requests
	admin := service.AccountCredentials{
		Name:     os.Getenv("ADMIN_NAME"),
		Email:    os.Getenv("ADMIN_EMAIL"),
		Password: os.Getenv("ADMIN_PASSWORD"),
	}
	if err := auth.EnsureAdministrator(ctx, admin); err != nil {
		return fmt.Errorf("configure administrator: %w", err)
	}
	if err := auth.CleanupExpiredSessions(ctx); err != nil {
		return fmt.Errorf("clean expired sessions: %w", err)
	}
	go cleanupExpiredSessions(ctx, auth)

	revision, err := store.GetMapRevision(ctx)
	if err != nil {
		return err
	}

	events := service.NewEvents(ctx, revision)
	defer events.Close()

	router := handlers.NewRouter(store, handlers.Config{
		MediaDir:      "media",
		Auth:          auth,
		Events:        events,
		SecureCookies: os.Getenv("COOKIE_SECURE") == "true",
	})

	// server initialization and startup
	srv := server.NewServer(":8080", router)
	log.Printf("Starting HTTP server on %s", srv.Addr)

	if err := server.Run(ctx, srv); err != nil {
		return err
	}

	log.Print("HTTP server stopped")
	return nil
}

func cleanupExpiredSessions(ctx context.Context, auth *service.AuthService) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := auth.CleanupExpiredSessions(ctx); err != nil {
				log.Printf("Clean expired sessions: %v", err)
			}
		}
	}
}
