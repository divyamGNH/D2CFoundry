package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/D2CFoundry/Signalling_v2/config"
	apphandlers "github.com/D2CFoundry/Signalling_v2/handlers"
	"github.com/D2CFoundry/Signalling_v2/middleware"
	"github.com/D2CFoundry/Signalling_v2/sfu"
	"github.com/D2CFoundry/Signalling_v2/storage"
	stunserver "github.com/D2CFoundry/Signalling_v2/stun"
	turnserver "github.com/D2CFoundry/Signalling_v2/turn"
	"github.com/D2CFoundry/Signalling_v2/websocket"
	"github.com/gorilla/handlers"
	"github.com/gorilla/mux"
)

// setupRoutes configures all API routes
func setupRoutes(store storage.Storage, wsHub *websocket.Hub, cfg *config.Config) *mux.Router {
	router := mux.NewRouter()

	signalHandler := apphandlers.NewSignalHandler(store)
	turnCredsHandler := apphandlers.NewTurnCredentialsHandler(store, cfg.TURNSecret, cfg.TURNPublicIP, cfg.TURNPort, cfg.TURNUsers)
	screenShareHandler := apphandlers.NewScreenShareHandler(store, wsHub)
	permissionHandler := apphandlers.NewPermissionHandler(store, wsHub)

	// ── Auth handler setup ───────────────────────────────────────────────────
	var authRepo storage.AuthRepository
	if pgStore, ok := store.(*storage.PostgresStorage); ok {
		authRepo = storage.NewAuthRepository(pgStore.DB)
	}

	// Room handler needs authRepo to resolve user profiles from JWT
	roomHandler := apphandlers.NewRoomHandler(store, wsHub, authRepo)

	if authRepo != nil {
		authHandler := apphandlers.NewAuthHandler(authRepo, apphandlers.AuthConfig{
			JWTSecret:      cfg.JWTSecret,
			GoogleClientID: cfg.GoogleClientID,
			AccessTokenTTL: time.Duration(cfg.AccessTokenTTLMin) * time.Minute,
			RefreshTTL:     time.Duration(cfg.RefreshTokenTTLDays) * 24 * time.Hour,
		})

		// Public auth routes
		router.HandleFunc("/auth/signup", authHandler.Signup).Methods("POST")
		router.HandleFunc("/auth/login", authHandler.Login).Methods("POST")
		router.HandleFunc("/auth/google", authHandler.GoogleLogin).Methods("POST")
		router.HandleFunc("/auth/refresh", authHandler.Refresh).Methods("POST")
		router.HandleFunc("/auth/logout", authHandler.Logout).Methods("POST")

		// Protected auth routes (require valid JWT)
		authMiddleware := middleware.RequireAuth(cfg.JWTSecret)
		protected := router.PathPrefix("/auth").Subrouter()
		protected.Use(authMiddleware)
		protected.HandleFunc("/logout-all", authHandler.LogoutAll).Methods("POST")
		protected.HandleFunc("/me", authHandler.Me).Methods("GET")
		protected.HandleFunc("/me", authHandler.UpdateMe).Methods("PATCH")
		protected.HandleFunc("/me/password", authHandler.ChangePassword).Methods("PATCH")
	} else {
		log.Println("WARNING: auth routes disabled (no PostgresStorage)")
	}

	// Build WS handler — enable SFU integration when SFU_URL is configured.
	var wsHandler *websocket.Handler
	log.Printf("[WS SETUP] Checking SFU configuration: cfg.SFUURL='%s'", cfg.SFUURL)
	if cfg.SFUURL != "" {
		log.Printf("[WS SETUP] SFU_URL is set to: %s", cfg.SFUURL)
		sfuClient := sfu.NewClient(cfg.SFUURL)
		wsHandler = websocket.NewHandlerWithSFU(wsHub, store, sfuClient, cfg.JWTSecret)
		log.Printf("[WS SETUP] SFU integration ENABLED (sfuUrl=%s)", cfg.SFUURL)
	} else {
		wsHandler = websocket.NewHandler(wsHub, store, cfg.JWTSecret)
		log.Println("[WS SETUP] SFU_URL is empty, SFU integration DISABLED (P2P relay mode)")
	}

	// WebSocket (no Methods - WebSocket upgrade, authenticated via ?token= query param)
	router.HandleFunc("/ws/{roomId}/{clientId}", wsHandler.ServeWS)

	// ── Protected room routes (require valid JWT) ─────────────────────────────
	if cfg.JWTSecret != "" {
		roomAuthMiddleware := middleware.RequireAuth(cfg.JWTSecret)
		roomProtected := router.PathPrefix("").Subrouter()
		roomProtected.Use(roomAuthMiddleware)
		roomProtected.HandleFunc("/createroom", roomHandler.CreateRoom).Methods("POST")
		roomProtected.HandleFunc("/joinroom/{roomId}", roomHandler.JoinRoom).Methods("POST")
		roomProtected.HandleFunc("/viewroom/{roomId}", roomHandler.ViewRoom).Methods("GET")
		roomProtected.HandleFunc("/leaveroom/{roomId}/{clientId}", roomHandler.LeaveRoom).Methods("DELETE")
	} else {
		// If no JWT secret configured, register room routes without auth (dev mode)
		log.Println("WARNING: room routes are unprotected (JWT_SECRET not set)")
		router.HandleFunc("/createroom", roomHandler.CreateRoom).Methods("POST")
		router.HandleFunc("/joinroom/{roomId}", roomHandler.JoinRoom).Methods("POST")
		router.HandleFunc("/viewroom/{roomId}", roomHandler.ViewRoom).Methods("GET")
		router.HandleFunc("/leaveroom/{roomId}/{clientId}", roomHandler.LeaveRoom).Methods("DELETE")
	}

	// TURN credentials (time-limited token when TURN_SECRET is set)
	router.HandleFunc("/room/{roomId}/{clientId}/turn-credentials", turnCredsHandler.GetTurnCredentials).Methods("GET")

	// Screen share (single sharer per room)
	router.HandleFunc("/room/{roomId}/{clientId}/screen-share/start", screenShareHandler.StartScreenShare).Methods("POST")
	router.HandleFunc("/room/{roomId}/{clientId}/screen-share/stop", screenShareHandler.StopScreenShare).Methods("POST")

	// Permissions (RBAC — host controls audio/video/screen-share per client)
	router.HandleFunc("/room/{roomId}/{clientId}/permissions", permissionHandler.GetPermissions).Methods("GET")
	router.HandleFunc("/room/{roomId}/{clientId}/permissions", permissionHandler.UpdatePermissions).Methods("PUT")

	// HTTP signaling routes (generic, used only for non-WebSocket tools or legacy polling)
	router.HandleFunc("/signal/{roomId}/{clientId}", signalHandler.SendSignal).Methods("POST")
	router.HandleFunc("/viewroom/{roomId}/{clientId}", signalHandler.GetMessages).Methods("GET")

	// Health check
	router.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}).Methods("GET")

	return router
}

// initializeStorage initializes PostgreSQL storage
func initializeStorage(cfg *config.Config) (storage.Storage, error) {
	log.Printf("[STORAGE INIT] Checking DATABASE_URL...")
	if cfg.DatabaseURL == "" {
		log.Println("[STORAGE INIT] ERROR: DATABASE_URL is empty!")
		return nil, fmt.Errorf("DATABASE_URL is required. Please set the DATABASE_URL environment variable")
	}

	log.Println("[STORAGE INIT] DATABASE_URL is set, connecting to PostgreSQL...")
	pgStorage, err := storage.NewPostgresStorage(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize PostgreSQL storage: %w", err)
	}

	log.Println("Using PostgreSQL storage")
	return pgStorage, nil
}

// run bootstraps and starts the HTTP/STUN/TURN servers.
// It is called from main.go (which first loads .env using godotenv).
func run() {
	// Load configuration
	cfg := config.LoadConfig()

	// Initialize storage (PostgreSQL required)
	store, err := initializeStorage(cfg)
	if err != nil {
		log.Fatal("Failed to initialize storage:", err)
	}

	// Start STUN server
	stunServer := stunserver.NewServer()
	stunAddr := "0.0.0.0:" + cfg.STUNPort
	if err := stunServer.Start(stunAddr); err != nil {
		log.Fatalf("Failed to start STUN server: %v", err)
	}
	log.Printf("STUN server started on %s", stunAddr)

	// Start TURN server (optional; requires TURN_PUBLIC_IP; uses token auth if TURN_SECRET set, else static TURN_USERS)
	var turnSrv *turnserver.Server
	if cfg.TURNPublicIP != "" {
		turnSrv, err = turnserver.NewServer(cfg.TURNPublicIP, cfg.TURNPort, cfg.TURNUsers, cfg.TURNRealm, cfg.TURNSecret, cfg.TURNMinPort, cfg.TURNMaxPort)
		if err != nil {
			log.Fatalf("Failed to create TURN server: %v", err)
		}
		if turnSrv != nil {
			if cfg.TURNSecret != "" {
				log.Printf("TURN server started on 0.0.0.0:%s (public IP %s, token auth, relay ports %d-%d)", cfg.TURNPort, cfg.TURNPublicIP, cfg.TURNMinPort, cfg.TURNMaxPort)
			} else {
				log.Printf("TURN server started on 0.0.0.0:%s (public IP %s, relay ports %d-%d)", cfg.TURNPort, cfg.TURNPublicIP, cfg.TURNMinPort, cfg.TURNMaxPort)
			}
		} else {
			log.Println("TURN server disabled (set TURN_PUBLIC_IP and either TURN_SECRET or TURN_USERS)")
		}
	} else {
		log.Println("TURN server disabled (set TURN_PUBLIC_IP to enable)")
	}

	// WebSocket hub
	wsHub := websocket.NewHub()

	// Setup routes
	router := setupRoutes(store, wsHub, cfg)

	// CORS configuration
	corsHandler := handlers.CORS(
		handlers.AllowedOrigins([]string{"*"}), // Allow all origins in development
		handlers.AllowedMethods([]string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}),
		handlers.AllowedHeaders([]string{"Content-Type", "Authorization", "ngrok-skip-browser-warning"}),
	)(router)

	// Start server
	addr := ":" + cfg.Port
	log.Printf("Signaling server starting on %s", addr)
	log.Println("API Endpoints:")
	log.Println("  ── Auth ──")
	log.Println("  POST   /auth/signup")
	log.Println("  POST   /auth/login")
	log.Println("  POST   /auth/google")
	log.Println("  POST   /auth/refresh")
	log.Println("  POST   /auth/logout")
	log.Println("  POST   /auth/logout-all       (requires Bearer JWT)")
	log.Println("  GET    /auth/me               (requires Bearer JWT)")
	log.Println("  PATCH  /auth/me               (requires Bearer JWT)")
	log.Println("  PATCH  /auth/me/password      (requires Bearer JWT)")
	log.Println("  ── Signalling ──")
	log.Println("  POST   /createroom            (requires Bearer JWT)")
	log.Println("  POST   /joinroom/{roomId}     (requires Bearer JWT)")
	log.Println("  DELETE /leaveroom/{roomId}/{clientId} (requires Bearer JWT)")
	log.Println("  GET    /viewroom/{roomId}      (requires Bearer JWT)")
	log.Println("  GET    /room/{roomId}/{clientId}/turn-credentials")
	log.Println("  POST   /room/{roomId}/{clientId}/screen-share/start")
	log.Println("  POST   /room/{roomId}/{clientId}/screen-share/stop")
	log.Println("  GET    /room/{roomId}/{clientId}/permissions")
	log.Println("  PUT    /room/{roomId}/{clientId}/permissions?by={hostId}")
	log.Println("  POST   /signal/{roomId}/{clientId}")
	log.Println("  GET    /viewroom/{roomId}/{clientId}")
	log.Println("  GET    /health")
	log.Println("  WS     /ws/{roomId}/{clientId}")
	log.Println("  WS SFU types: sfu-join, sfu-offer, sfu-answer, sfu-ice, sfu-subscribe, sfu-unsubscribe")
	log.Println("CORS enabled for all origins")

	// ── Graceful Shutdown ────────────────────────────────────────────────────
	// Create the HTTP server explicitly so we can call Shutdown().
	httpServer := &http.Server{
		Addr:    addr,
		Handler: corsHandler,
	}

	// Listen for OS signals in a goroutine.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-quit
		log.Println("Shutdown signal received, draining connections...")

		// Give active requests up to 10 seconds to finish.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("HTTP server forced shutdown: %v", err)
		}
	}()

	// Determine TLS vs plain HTTP
	certFile := cfg.TLSCertFile
	keyFile := cfg.TLSKeyFile
	useTLS := false

	if certFile != "" && keyFile != "" {
		if _, certErr := os.Stat(certFile); certErr == nil {
			if _, keyErr := os.Stat(keyFile); keyErr == nil {
				useTLS = true
			}
		}
	}

	var serverErr error
	if useTLS {
		log.Println("Starting HTTPS server with TLS")
		serverErr = httpServer.ListenAndServeTLS(certFile, keyFile)
	} else {
		log.Println("Starting HTTP server (TLS files not found or not configured)")
		serverErr = httpServer.ListenAndServe()
	}

	// http.ErrServerClosed is expected after Shutdown() — not a real error.
	if serverErr != nil && serverErr != http.ErrServerClosed {
		log.Fatal("Server failed to start:", serverErr)
	}

	// ── Cleanup ──────────────────────────────────────────────────────────────
	log.Println("Shutting down auxiliary services...")
	stunServer.Stop()
	if turnSrv != nil {
		if err := turnSrv.Close(); err != nil {
			log.Printf("TURN server close: %v", err)
		}
	}

	log.Println("Server stopped cleanly.")
}
