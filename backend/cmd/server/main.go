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

	"pmo/backend/internal/config"
	"pmo/backend/internal/database"
	"pmo/backend/internal/handler"
	"pmo/backend/internal/middleware"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/service"
)

func main() {
	cfg := config.Load()

	if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
		log.Fatalf("gagal menyiapkan private storage: %v", err)
	}

	db, err := database.OpenSQLite(cfg.DBPath)
	if err != nil {
		log.Fatalf("gagal koneksi sqlite: %v", err)
	}
	defer db.Close()

	authRepo := repository.NewAuthRepository(db)
	authSvc := service.NewAuthService(authRepo, cfg.SessionTTL)
	authHandler := handler.NewAuthHandler(authSvc, cfg.CookieSecure, cfg.StorageDir)

	authMW := middleware.Authenticate(authSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Auth & Profil
	mux.HandleFunc("POST /api/v1/auth/register", authHandler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", authHandler.Login)
	mux.Handle("POST /api/v1/auth/logout", authMW(http.HandlerFunc(authHandler.Logout)))
	mux.Handle("GET /api/v1/auth/me", authMW(http.HandlerFunc(authHandler.Me)))
	mux.Handle("GET /api/v1/profile", authMW(http.HandlerFunc(authHandler.GetProfile)))
	mux.Handle("PUT /api/v1/profile", authMW(http.HandlerFunc(authHandler.UpsertProfile)))
	mux.Handle("POST /api/v1/profile/photo", authMW(http.HandlerFunc(authHandler.UploadProfilePhoto)))
	mux.Handle("GET /api/v1/profile/photo", authMW(http.HandlerFunc(authHandler.GetProfilePhoto)))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           middleware.CORS(cfg.FrontendOrigin)(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("PMO backend berjalan di http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
