package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chat.com/internal/config"
	"chat.com/internal/handler"
	"chat.com/internal/httpserver"
	"chat.com/internal/repository"
	"chat.com/internal/service"
	"chat.com/pkg/ws"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Print("No .env file found")
	}
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatal("failed to connect to database")
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		log.Fatal("failed to ping database")
	}

	msgRepo := repository.NewMessageRepository(pool)
	userRepo := repository.NewUserRepository(pool)
	convRepo := repository.NewConversationRepository(pool)
	moderationRepo := repository.NewModerationRepository(pool)
	statsRepo := repository.NewStatsRepository(pool)
	announceRepo := repository.NewAnnouncementRepository(pool)
	appRepo := repository.NewAppVersionRepository(pool)
	randomRepo := repository.NewRandomRepository(pool)

	authSvc := service.NewAuthService(userRepo, cfg.JWTSecret)
	chatSvc := service.NewConversationService(userRepo, convRepo, msgRepo)
	adminSvc := service.NewAdminService(userRepo, moderationRepo, statsRepo, announceRepo, appRepo)
	randomSvc := service.NewRandomService(randomRepo)

	origins := httpserver.AllowedOrigins(cfg.FrontendURL)
	touchLastSeen := func(userID int64) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = authSvc.TouchLastSeen(ctx, userID)
	}
	recordPresence := func(userID int64, platform string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = authSvc.RecordPresence(ctx, userID, platform)
	}
	hub := ws.NewHub(httpserver.OriginChecker(origins), recordPresence, touchLastSeen)
	hub.SetAppUpdateProvider(adminSvc.AppUpdatePayload)
	adminRT := service.NewAdminRealtime(adminSvc, randomSvc, hub)

	var randomH *handler.RandomHandler
	randomHub := ws.NewRandomHub(
		httpserver.OriginChecker(origins),
		httpserver.RandomReconnectGrace(),
		func(guestID string) {
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := randomSvc.UpsertConnection(c, guestID); err != nil {
				log.Printf("random upsert connection %s: %v", guestID, err)
			}
			adminRT.NotifyRandomStats()
		},
		func(guestID string) {
			randomH.GuestGone(guestID)
		},
	)
	randomH = handler.NewRandom(randomSvc, randomHub, cfg.JWTSecret)
	randomH.SetOnChange(adminRT.NotifyRandomStats)

	httpserver.StartJobs(ctx, adminSvc, adminRT, randomSvc, hub, randomHub)
	handlerHTTP := httpserver.New(cfg, authSvc, chatSvc, adminSvc, adminRT, randomSvc, hub, randomHub, randomH)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handlerHTTP,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("Server listening on port %s", cfg.Port)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server error: %v", err)
		}
	case <-ctx.Done():
		log.Print("Shutting down...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}
