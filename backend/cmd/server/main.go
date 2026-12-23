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

	"pulsepoll-backend/internal/config"
	"pulsepoll-backend/internal/handlers"
	"pulsepoll-backend/internal/realtime"
	"pulsepoll-backend/internal/repository"
	"pulsepoll-backend/internal/service"

	"go.mongodb.org/mongo-driver/mongo/readpref"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	startupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	mongoClient, db, err := repository.ConnectMongo(startupCtx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		log.Fatalf("mongodb connection failed: %v", err)
	}
	log.Printf("[INFO] Connected to MongoDB database %q", cfg.MongoDB)

	redisStore, err := realtime.NewRedisStore(startupCtx, cfg.RedisURL)
	if err != nil {
		_ = mongoClient.Disconnect(context.Background())
		log.Fatalf("redis connection failed: %v", err)
	}
	log.Println("[INFO] Connected to Redis")

	userRepo := repository.NewMongoUserRepository(db)
	pollRepo := repository.NewMongoPollRepository(db)
	voteRepo := repository.NewMongoVoteRepository(db)

	authSvc := service.NewAuthService(userRepo, redisStore, cfg.JWTSecret, cfg.JWTExpiry, cfg.AuthRateLimitMin)
	pollSvc := service.NewPollService(pollRepo, voteRepo, redisStore, cfg.VoteRateLimitMin)
	hub := realtime.NewHub(redisStore)

	healthHandler := handlers.NewHealthHandler(
		func(ctx context.Context) error {
			return mongoClient.Ping(ctx, readpref.Primary())
		},
		redisStore,
	)

	router := handlers.NewRouter(cfg, authSvc, pollSvc, hub, healthHandler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("[INFO] PulsePoll API listening on :%s (allowed origins: %v)", cfg.Port, cfg.AllowedOrigins)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server listen error: %v", err)
		}
	}()

	// Graceful shutdown on SIGINT / SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[INFO] Shutting down server...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[WARN] HTTP server shutdown error: %v", err)
	}

	// Close WebSocket hub, drain pending durable MongoDB vote writes, then close Redis & Mongo.
	hub.Shutdown()
	pollSvc.Close()
	_ = redisStore.Close()
	_ = mongoClient.Disconnect(shutdownCtx)
	log.Println("[INFO] Shutdown complete.")
}
