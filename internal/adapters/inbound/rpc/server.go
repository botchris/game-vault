// Package rpc is the driving adapter: it exposes the application use cases over ConnectRPC
// (Connect, gRPC and gRPC-Web protocols) and optionally serves the built web UI.
package rpc

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"connectrpc.com/connect"
	connectcors "connectrpc.com/cors"
	"github.com/rs/cors"

	appauth "gamevault/internal/application/auth"
	"gamevault/internal/application/media"
	"gamevault/internal/config"
	"gamevault/internal/gen/gamevault/v1/gamevaultv1connect"
)

// Handlers groups the service implementations to mount.
type Handlers struct {
	Games   *GameHandler
	Sources *SourceHandler
	System  *SystemHandler
	Logs    *LogHandler

	// MediaRPC serves the provider, cover, lookup and metadata services.
	MediaRPC *MediaHandler

	// Covers, Assets, Photos and Proxy serve the images over plain HTTP.
	Covers *media.Covers
	Assets *media.Assets
	Photos *media.Photos
	Proxy  *media.ImageProxy
	Auth   *AuthHandler

	// Fields serves the custom field definitions.
	Fields *FieldHandler

	// Valuation serves the second-hand price estimates.
	Valuation *ValuationHandler

	// Health serves what needs the user's attention.
	Health *HealthHandler

	// Ownership serves the "do I own it?" lookup.
	Ownership *OwnershipHandler

	// Home serves the home page's external blocks.
	Home *HomeHandler

	// Catalog serves the catalog of game systems.
	Catalog *CatalogHandler

	// Notifications serves the notification connections.
	Notifications *NotificationHandler

	// AuthService identifies callers for every request (see authMiddleware).
	AuthService *appauth.Service
}

// Options configures the HTTP handler.
type Options struct {
	// UIDir is a directory with the built web app (web/dist). Empty disables serving it.
	UIDir string

	// CORSOrigins lists origins allowed to call the API from a browser, for a UI hosted elsewhere.
	CORSOrigins []string

	// Log receives RPC logs. Optional.
	Log *slog.Logger
}

// NewHTTPHandler mounts the Connect services and, if configured, the web UI.
func NewHTTPHandler(h Handlers, opts Options) http.Handler {
	log := opts.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	ic := connect.WithInterceptors(loggingInterceptor(log))
	mux := http.NewServeMux()
	mux.Handle(gamevaultv1connect.NewGameServiceHandler(h.Games, ic))
	mux.Handle(gamevaultv1connect.NewSourceServiceHandler(h.Sources, ic))
	mux.Handle(gamevaultv1connect.NewSystemServiceHandler(h.System, ic))
	mux.Handle(gamevaultv1connect.NewLogServiceHandler(h.Logs, ic))
	mux.Handle(gamevaultv1connect.NewProviderServiceHandler(h.MediaRPC, ic))
	mux.Handle(gamevaultv1connect.NewCoverServiceHandler(h.MediaRPC, ic))
	mux.Handle(gamevaultv1connect.NewLookupServiceHandler(h.MediaRPC, ic))
	mux.Handle(gamevaultv1connect.NewMetadataServiceHandler(h.MediaRPC, ic))
	mux.Handle(gamevaultv1connect.NewAuthServiceHandler(h.Auth, ic))
	mux.Handle(gamevaultv1connect.NewValuationServiceHandler(h.Valuation, ic))
	mux.Handle(gamevaultv1connect.NewFieldServiceHandler(h.Fields, ic))
	mux.Handle(gamevaultv1connect.NewHealthServiceHandler(h.Health, ic))
	mux.Handle(gamevaultv1connect.NewHomeServiceHandler(h.Home, ic))
	mux.Handle(gamevaultv1connect.NewCatalogServiceHandler(h.Catalog, ic))
	mux.Handle(gamevaultv1connect.NewNotificationServiceHandler(h.Notifications, ic))
	mux.Handle(gamevaultv1connect.NewOwnershipServiceHandler(h.Ownership, ic, connect.WithReadMaxBytes(ownershipMaxBytes)))
	mux.Handle("GET "+ssoLoginPath, ssoLoginHandler(h.AuthService, log))
	mux.Handle("GET "+config.OIDCCallbackPath, ssoCallbackHandler(h.AuthService, log))
	mux.Handle("GET /media/covers/{id}", coverHandler(h.Covers))
	mux.Handle("GET /media/covers/{id}/{system...}", coverHandler(h.Covers))
	mux.Handle("GET /media/proxy", imageProxyHandler(h.Proxy))
	mux.Handle("GET /media/games/{id}/assets/{name}", gameAssetHandler(h.Assets))
	mux.Handle("POST /media/photos", photoUploadHandler(h.Photos))
	mux.Handle("GET /media/photos/{id}", photoHandler(h.Photos, false))
	mux.Handle("GET /media/photos/{id}/thumb", photoHandler(h.Photos, true))

	if opts.UIDir != "" {
		mux.Handle("/", spa(opts.UIDir))
	}

	handler := authMiddleware(h.AuthService, mux)
	if len(opts.CORSOrigins) > 0 {
		handler = cors.New(cors.Options{
			AllowedOrigins: opts.CORSOrigins,
			AllowedMethods: connectcors.AllowedMethods(),
			// Only the configured origins may send the photo upload header (see photoUploadHeader).
			AllowedHeaders: append(connectcors.AllowedHeaders(), photoUploadHeader),
			ExposedHeaders: connectcors.ExposedHeaders(),
		}).Handler(handler)
	}

	return handler
}

// spa serves static files from dir and falls back to index.html for client-side routes.
// index.html is never cached so a new build is picked up on reload; Vite's assets are
// content-hashed, so they can be cached forever.
func spa(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
		if info, err := os.Stat(p); err != nil || info.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))

			return
		}

		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}

		files.ServeHTTP(w, r)
	})
}
