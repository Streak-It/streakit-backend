package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/niteshs1/streakit-api/internal/config"
	"github.com/niteshs1/streakit-api/internal/database"
	"github.com/niteshs1/streakit-api/internal/server"
)

//	@title						StreakIt API
//	@version					1.0
//	@description				StreakIt API for four roles: super admin, admin, partner and attendee.
//	@description				Staff manage the team, partners, venues, artists and events. Partners read stats and feedback for assigned events. Attendees check in, earn points, streaks and badges, and leave ratings.
//	@description				Auth uses HttpOnly cookies: call POST /auth/login (or /auth/register) first; the browser then sends `access_token` automatically.
//	@description				All POST/PUT/PATCH requests must send `Content-Type: application/json`.
//	@description				Endpoints are grouped by the role that can call them, then by resource. An endpoint shared by several roles is listed under each of them.
//	@BasePath					/api/v1
//	@schemes					http https
//	@tag.name					Public
//	@tag.description			No login needed: register, log in, refresh, log out and health checks. Start here with POST /auth/login.
//	@tag.name					Any logged-in user
//	@tag.description			Works for all four roles once logged in: own profile and password.
//	@tag.name					Super Admin
//	@tag.description			Role super_admin, the main admin. Sees and manages everything. Only this role can create, edit, block or change the role of team users, and block or unblock attendees.
//	@tag.name					Admin (Sub-admin)
//	@tag.description			Role admin, the sub-admin. Manages venues and artists, but only the partners and events they created, and sees only attendees who checked in to their events. Team users are read-only.
//	@tag.name					Partner
//	@tag.description			Role partner. Read-only: events assigned to them, with stats and feedback.
//	@tag.name					Attendee
//	@tag.description			Role attendee, the app user. Browse events, check in, rate, and see own history, points and badges.
//	@tag.name					Public - Auth
//	@tag.description			Register as an attendee, log in, refresh the session, log out.
//	@tag.name					Public - Health
//	@tag.description			Is the API up and ready.
//	@tag.name					Any logged-in user - My account
//	@tag.description			Get the logged-in user and change own password.
//	@tag.name					Super Admin - Team
//	@tag.description			Staff accounts: create, edit, block, unblock, change role.
//	@tag.name					Super Admin - Partners
//	@tag.description			All partner accounts.
//	@tag.name					Super Admin - Attendees
//	@tag.description			All attendee accounts, with block and unblock.
//	@tag.name					Super Admin - Venues
//	@tag.description			Places where events happen.
//	@tag.name					Super Admin - Artists
//	@tag.description			Artists used in event lineups.
//	@tag.name					Super Admin - Events
//	@tag.description			All events: create, edit, lineup, publish, cancel, postpone, assign partner, stats, feedback.
//	@tag.name					Super Admin - Audit log
//	@tag.description			Who changed what, and when.
//	@tag.name					Admin (Sub-admin) - Team
//	@tag.description			View staff accounts (read-only).
//	@tag.name					Admin (Sub-admin) - Partners
//	@tag.description			Only partners this admin created.
//	@tag.name					Admin (Sub-admin) - Attendees
//	@tag.description			View attendees who checked in to this admin's events (read-only).
//	@tag.name					Admin (Sub-admin) - Venues
//	@tag.description			Places where events happen.
//	@tag.name					Admin (Sub-admin) - Artists
//	@tag.description			Artists used in event lineups.
//	@tag.name					Admin (Sub-admin) - Events
//	@tag.description			Only events this admin created: edit, lineup, publish, cancel, postpone, assign partner, stats, feedback.
//	@tag.name					Admin (Sub-admin) - Audit log
//	@tag.description			Who changed what, and when.
//	@tag.name					Partner - My events
//	@tag.description			Events assigned to this partner.
//	@tag.name					Partner - Stats and feedback
//	@tag.description			Attendance, ratings and comments for an assigned event.
//	@tag.name					Attendee - Events
//	@tag.description			Browse published events, check in, leave a rating.
//	@tag.name					Attendee - My progress
//	@tag.description			History, points, streaks and badges.
//	@securityDefinitions.apikey	CookieAuth
//	@in							cookie
//	@name						access_token
//	@description				HttpOnly session cookie set by POST /auth/login.

func main() {
	// All real work lives in run() so deferred cleanup (DB pool close,
	// signal unregistration) always executes; os.Exit skips defers.
	if err := run(); err != nil {
		slog.Error("application exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.App.LogLevel,
	})).With("app", cfg.App.Name, "env", cfg.App.Env)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.NewPostgres(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("database connection: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("closing database", "error", err)
		} else {
			logger.Info("database connection closed")
		}
	}()
	logger.Info("database connected")

	httpServer, err := server.New(ctx, cfg, db, logger)
	if err != nil {
		return err
	}

	// Bind synchronously so "port already in use" fails fast and the
	// "server started" log is only emitted once we are actually listening.
	listener, err := net.Listen("tcp", httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", httpServer.Addr, err)
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server started", "address", listener.Addr().String())
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
		close(serverErrors)
	}()

	select {
	case err := <-serverErrors:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	// Restore default signal behaviour: a second Ctrl+C / SIGTERM now
	// terminates immediately instead of being swallowed.
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		_ = httpServer.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	logger.Info("server stopped gracefully")
	return nil
}
