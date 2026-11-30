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
	"pmo/backend/internal/model"
	"pmo/backend/internal/repository"
	"pmo/backend/internal/security"
	"pmo/backend/internal/service"
)

func main() {
	cfg := config.Load()

	if err := os.MkdirAll(cfg.StorageDir, 0o750); err != nil {
		log.Fatalf("gagal menyiapkan private storage: %v", err)
	}
	if err := os.MkdirAll(cfg.VaultDir, 0o750); err != nil {
		log.Fatalf("gagal menyiapkan vault storage: %v", err)
	}

	envelopeMgr, err := security.NewEnvelopeManagerFromBase64(cfg.MasterKeyB64, cfg.KeyVersion)
	if err != nil {
		log.Fatalf("gagal inisialisasi master key: %v", err)
	}

	db, err := database.OpenSQLite(cfg.DBPath)
	if err != nil {
		log.Fatalf("gagal koneksi sqlite: %v", err)
	}
	defer db.Close()

	authRepo := repository.NewAuthRepository(db)
	authSvc := service.NewAuthService(authRepo, cfg.SessionTTL)
	authHandler := handler.NewAuthHandler(authSvc, cfg.CookieSecure, cfg.StorageDir)

	vaultRepo := repository.NewVaultRepository(db)
	vaultSvc := service.NewVaultService(vaultRepo, envelopeMgr, cfg.VaultDir)
	vaultHandler := handler.NewVaultHandler(vaultSvc)

	roomRepo := repository.NewRoomRepository(db)
	loanRepo := repository.NewLoanRepo(db)
	roomSvc := service.NewRoomService(roomRepo, loanRepo, cfg.StorageDir)
	roomHandler := handler.NewRoomHandler(roomSvc)

	signingRepo := repository.NewSigningRepository(db)
	signingSvc := service.NewSigningService(signingRepo, authRepo)
	signingHandler := handler.NewSigningHandler(signingSvc)

	authMW := middleware.Authenticate(authSvc)
	profileMW := middleware.RequireCompleteProfile
	providerMW := middleware.RequireRole(model.RoleProvider)
	borrowerMW := middleware.RequireRole(model.RoleBorrower)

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

	// Brankas Dokumen (AES-256-GCM) & Berbagi Privat (X25519)
	withAuthProfile := func(h http.HandlerFunc) http.Handler {
		return authMW(profileMW(h))
	}
	mux.Handle("GET /api/v1/vault/documents", withAuthProfile(vaultHandler.ListMy))
	mux.Handle("POST /api/v1/vault/documents", withAuthProfile(vaultHandler.Upload))
	mux.Handle("GET /api/v1/vault/documents/{docId}/download", withAuthProfile(vaultHandler.DownloadOwn))
	mux.Handle("DELETE /api/v1/vault/documents/{docId}", withAuthProfile(vaultHandler.DeleteOwn))
	mux.Handle("GET /api/v1/vault/documents/{docId}/audit", withAuthProfile(vaultHandler.ListAudit))

	mux.Handle("GET /api/v1/vault/keys/status", withAuthProfile(vaultHandler.KeyStatus))
	mux.Handle("POST /api/v1/vault/keys/init", withAuthProfile(vaultHandler.InitKeypair))
	mux.Handle("POST /api/v1/vault/documents/{docId}/share-requests", withAuthProfile(vaultHandler.RequestShare))
	mux.Handle("GET /api/v1/vault/share-requests/incoming", withAuthProfile(vaultHandler.ListIncomingShares))
	mux.Handle("GET /api/v1/vault/share-requests/outgoing", withAuthProfile(vaultHandler.ListOutgoingShares))
	mux.Handle("POST /api/v1/vault/share-requests/{reqId}/approve", withAuthProfile(vaultHandler.ApproveShare))
	mux.Handle("POST /api/v1/vault/share-requests/{reqId}/reject", withAuthProfile(vaultHandler.RejectShare))
	mux.Handle("POST /api/v1/vault/share-requests/{reqId}/revoke", withAuthProfile(vaultHandler.RevokeShare))
	mux.Handle("POST /api/v1/vault/share-requests/{reqId}/download", withAuthProfile(vaultHandler.DownloadShared))

	withProvider := func(h http.HandlerFunc) http.Handler {
		return authMW(profileMW(providerMW(h)))
	}
	withBorrower := func(h http.HandlerFunc) http.Handler {
		return authMW(profileMW(borrowerMW(h)))
	}

	// Provider Room, Form, Members & Loans
	mux.Handle("POST /api/v1/provider/rooms", withProvider(roomHandler.CreateRoom))
	mux.Handle("GET /api/v1/provider/rooms/me", withProvider(roomHandler.GetMyRoom))
	mux.Handle("PUT /api/v1/provider/rooms/me", withProvider(roomHandler.UpdateSettings))
	mux.Handle("POST /api/v1/provider/rooms/me/photo", withProvider(roomHandler.UpdatePhoto))
	mux.Handle("GET /api/v1/provider/rooms/me/photo", withProvider(roomHandler.GetRoomPhoto))
	mux.Handle("PUT /api/v1/provider/rooms/me/form", withProvider(roomHandler.PublishForm))
	mux.Handle("GET /api/v1/provider/rooms/me/applications", withProvider(roomHandler.ListApplications))
	mux.Handle("POST /api/v1/provider/applications/{appId}/approve", withProvider(roomHandler.ApproveApplication))
	mux.Handle("POST /api/v1/provider/applications/{appId}/reject", withProvider(roomHandler.RejectApplication))
	mux.Handle("GET /api/v1/provider/rooms/me/members", withProvider(roomHandler.ListMembers))
	mux.Handle("GET /api/v1/provider/rooms/me/leave-requests", withProvider(roomHandler.ListLeaveRequests))
	mux.Handle("POST /api/v1/provider/leave-requests/{reqId}/approve", withProvider(roomHandler.ApproveLeave))
	mux.Handle("POST /api/v1/provider/leave-requests/{reqId}/reject", withProvider(roomHandler.RejectLeave))
	mux.Handle("POST /api/v1/provider/items", withProvider(roomHandler.CreateItem))
	mux.Handle("GET /api/v1/provider/items", withProvider(roomHandler.ListItems))
	mux.Handle("GET /api/v1/provider/loans", withProvider(roomHandler.ListLoans))
	mux.Handle("POST /api/v1/provider/loans/{loanId}/reject", withProvider(roomHandler.TransitionLoan))
	mux.Handle("POST /api/v1/provider/loans/{loanId}/handover", withProvider(roomHandler.TransitionLoan))
	mux.Handle("POST /api/v1/provider/loans/{loanId}/return", withProvider(roomHandler.TransitionLoan))

	// Borrower Room Search, Application, Leave & Loans
	mux.Handle("GET /api/v1/borrower/rooms/lookup", withBorrower(roomHandler.LookupRoom))
	mux.Handle("POST /api/v1/borrower/rooms/{roomId}/apply", withBorrower(roomHandler.ApplyToRoom))
	mux.Handle("GET /api/v1/borrower/dashboard", withBorrower(roomHandler.GetBorrowerDashboard))
	mux.Handle("POST /api/v1/borrower/rooms/{roomId}/leave", withBorrower(roomHandler.LeaveRoom))
	mux.Handle("GET /api/v1/borrower/rooms/{roomId}/items", withBorrower(roomHandler.ListItemsForBorrower))
	mux.Handle("POST /api/v1/borrower/rooms/{roomId}/loans", withBorrower(roomHandler.CreateLoan))
	mux.Handle("GET /api/v1/borrower/loans", withBorrower(roomHandler.ListMyLoans))

	// Shared Files & Public Room Photo
	mux.Handle("GET /api/v1/files/{fileId}", withAuthProfile(roomHandler.DownloadStoredFile))
	mux.Handle("GET /api/v1/rooms/{roomId}/photo", authMW(http.HandlerFunc(roomHandler.GetRoomPhoto)))

	// PDF Digital Signing & Verification (Tugas 3: ECDSA-P256-SHA256)
	mux.Handle("GET /api/v1/signing/status", withAuthProfile(signingHandler.GetStatus))
	mux.Handle("POST /api/v1/signing/keys/init", withAuthProfile(signingHandler.InitKey))
	mux.Handle("POST /api/v1/signing/sign", withAuthProfile(signingHandler.SignPDF))
	mux.Handle("POST /api/v1/signing/verify", withAuthProfile(signingHandler.VerifyPDF))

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
