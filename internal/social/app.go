package social

import (
	"context"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/internal/notification"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"
	"github.com/valkey-io/valkey-go"
)

type App struct {
	HTTP          *http.Server
	hub           *Hub
	pubsub        *PubSubService
	matchEvents   *MatchEventSubscriber
	matchmaker    *MatchmakerClient
	profile       *ProfileClient
	notifications notification.Service
	db            *pgxpool.Pool
	valkey        valkey.Client
}

func NewApp(cfg *config.Config, db *pgxpool.Pool, valkeyClient valkey.Client) (*App, error) {

	// store setup
	baseStore := cache.NewValkeyStore(valkeyClient)
	wsStore, ok := baseStore.(WSStore)
	if !ok {
		return nil, fmt.Errorf("valkey store does not implement WSStore")
	}

	// Wire layers
	hub := NewHub(cfg.WSJSONMode)
	repo := NewWSRepository(db)
	presence := NewPresenceStore(wsStore, cfg.WSPresenceTTL)
	pubsub := NewPubSubService(wsStore, hub)
	matchEvents := NewMatchEventSubscriber(wsStore, hub, pubsub, repo, presence)

	notificationRepo := notification.NewRepository(db)
	notificationDelivery := NewNotificationDelivery(hub, pubsub)
	notificationSvc := notification.NewService(notificationRepo, notificationDelivery)

	authSvc, err := NewAuthService(cfg)
	if err != nil {
		return nil, fmt.Errorf("auth service: %w", err)
	}

	matchmakerClient, err := NewMatchmakerClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("matchmaker client: %w", err)
	}

	profileClient, err := NewProfileClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("profile client: %w", err)
	}

	notificationHandler := NewNotificationHandler(notificationSvc)
	socialSvc := NewSocialHandler(hub, pubsub, presence, repo, baseStore, matchmakerClient, profileClient)
	party := NewPartyHandler(hub, pubsub, repo, notificationSvc)
	router := NewRouter(socialSvc, party, presence, notificationHandler)
	handler := NewWSHandler(hub, router, presence, pubsub, repo, cfg, matchmakerClient)

	// Routes
	r := chi.NewRouter()

	r.Use(chimiddleware.RequestID)
	r.Use(middleware.RequestLogger)

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   []string{"GET", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: true,
	}))

	// health check
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok","service":"social-server"}`))
	})

	r.With(
		middleware.WSConnectRateLimiter(baseStore, cfg.WSConnectRateLimit, cfg.WSConnectRateWindow, cfg.TrustProxyHeaders),
		middleware.RequireWSAuth(authSvc),
	).Get("/ws", handler.ServeHTTP)

	// browser demo client, local development only
	if cfg.DevMode {
		r.Get("/demo", serveDemo)
	}

	return &App{
		hub:           hub,
		pubsub:        pubsub,
		matchEvents:   matchEvents,
		matchmaker:    matchmakerClient,
		profile:       profileClient,
		notifications: notificationSvc,
		db:            db,
		valkey:        valkeyClient,
		HTTP: &http.Server{
			Addr:         ":" + cfg.PortSocial,
			Handler:      r,
			ReadTimeout:  cfg.HTTPReadTimeout,
			WriteTimeout: cfg.HTTPWriteTimeout,
			IdleTimeout:  cfg.HTTPIdleTimeout,
		},
	}, nil
}

func (a *App) Start(ctx context.Context) {
	go a.pubsub.Subscribe(ctx)
	go a.matchEvents.Subscribe(ctx)
}

func (a *App) Shutdown(ctx context.Context) {
	a.hub.Shutdown(ctx)
	a.matchmaker.Close()
	a.HTTP.Shutdown(ctx)
	a.valkey.Close()
	a.db.Close()
}
