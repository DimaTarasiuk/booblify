package httpserver

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"chat.com/internal/config"
	"chat.com/internal/domain"
	"chat.com/internal/handler"
	"chat.com/internal/service"
	"chat.com/pkg/ws"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"
)

const randomReconnectGrace = 90 * time.Second

func AllowedOrigins(frontendURL string) []string {
	allowed := []string{
		"http://localhost:*",
		"http://127.0.0.1:*",
	}
	for origin := range strings.SplitSeq(frontendURL, ",") {
		if origin = strings.TrimSpace(strings.TrimSuffix(origin, "/")); origin != "" {
			allowed = append(allowed, origin)
		}
	}
	return allowed
}

func OriginChecker(allowed []string) func(r *http.Request) bool {
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		if strings.EqualFold(u.Host, r.Host) {
			return true
		}
		for _, pattern := range allowed {
			if matchOrigin(pattern, origin) {
				return true
			}
		}
		return false
	}
}

func matchOrigin(pattern, origin string) bool {
	prefix, suffix, wildcard := strings.Cut(pattern, "*")
	if !wildcard {
		return strings.EqualFold(pattern, origin)
	}
	return len(origin) >= len(prefix)+len(suffix) &&
		strings.HasPrefix(origin, prefix) &&
		strings.HasSuffix(origin, suffix)
}

func New(
	cfg config.Config,
	authSvc *service.AuthService,
	chatSvc *service.ConversationService,
	adminSvc *service.AdminService,
	adminRT *service.AdminRealtime,
	randomSvc *service.RandomService,
	hub *ws.Hub,
	randomHub *ws.RandomHub,
	randomH *handler.RandomHandler,
) http.Handler {
	authH := handler.NewAuth(authSvc, cfg.JWTSecret)
	chatH := handler.NewConversation(chatSvc, hub)
	adminH := handler.NewAdmin(adminSvc, adminRT, randomSvc)
	origins := AllowedOrigins(cfg.FrontendURL)

	r := chi.NewRouter()
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type", "Authorization"},
	}))
	r.Use(handler.LimitBody)

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	r.Get("/api/app/version", adminH.GetAppVersion)
	r.With(rateLimitByIP(10, time.Minute), adminH.AppVersionAuth(authH, cfg.AppVersionToken)).Post("/api/admin/app-version", adminH.SetAppVersion)
	r.With(rateLimitByIP(10, time.Minute)).Post("/api/login", authH.Login)
	r.With(rateLimitByIP(5, time.Hour)).Post("/api/register", authH.Register)
	r.Get("/ws", authH.WSAuth(chatH.ServeWS))
	r.Get("/ws/presence", authH.WSAuth(chatH.ServePresence))

	r.With(rateLimitByIP(20, time.Hour)).Post("/api/random/start", randomH.Start)
	r.Get("/ws/random", randomH.WSAuth(randomH.ServeWS))
	r.Group(func(r chi.Router) {
		r.Use(randomH.Middleware)
		r.With(rateLimitByGuest(30, time.Minute)).Post("/api/random/search", randomH.Search)
		r.Delete("/api/random/search", randomH.Cancel)
		r.Post("/api/random/skip", randomH.Skip)
		r.Get("/api/random/messages", randomH.Messages)
		r.With(rateLimitByGuest(30, time.Minute)).Post("/api/random/messages", randomH.Send)
	})

	r.Group(func(r chi.Router) {
		r.Use(authH.Middleware)
		r.Get("/api/me", authH.Me)
		r.Patch("/api/me", authH.UpdateProfile)
		r.Get("/api/users", chatH.SearchUsers)
		r.Get("/api/conversations", chatH.List)
		r.Post("/api/conversations", chatH.Create)
		r.Post("/api/conversations/{id}/hide", chatH.Hide)
		r.Post("/api/conversations/{id}/unhide", chatH.Unhide)
		r.Post("/api/conversations/{id}/dismiss", chatH.Dismiss)
		r.With(rateLimitByUser(8, time.Minute)).Post("/api/hidden/unlock", chatH.Unlock)
		r.Get("/api/conversations/{id}/messages", chatH.GetMessages)
		r.Post("/api/conversations/{id}/messages", chatH.SendMessage)
		r.Post("/api/conversations/{id}/read", chatH.MarkRead)
		r.Patch("/api/conversations/{id}/messages/{msgId}", chatH.EditMessage)
		r.Get("/api/announcements/pending", adminH.PendingAnnouncements)
		r.Post("/api/announcements/{id}/ack", adminH.AckAnnouncement)
		r.With(rateLimitByUser(5, 10*time.Minute)).Post("/api/feedback", adminH.CreateFeedback)

		r.Route("/api/admin", func(r chi.Router) {
			r.Use(authH.RequireRoles(domain.RoleHead))
			r.Get("/users", adminH.ListAllUsers)
			r.Post("/users/role", adminH.SetRole)
			r.Get("/users/{username}", adminH.UserCard)
			r.Post("/users/{username}/ban", adminH.Ban)
			r.Post("/users/{username}/unban", adminH.Unban)
			r.Post("/users/{username}/kick", adminH.Kick)
			r.Get("/stats", adminH.Stats)
			r.Get("/stats/detail", adminH.StatsDetail)
			r.Get("/registrations", adminH.Registrations)
			r.Get("/announcements", adminH.ListAnnouncements)
			r.Post("/announcements", adminH.CreateAnnouncement)
			r.Get("/feedback", adminH.ListFeedback)
			r.Get("/feedback/unread", adminH.UnreadFeedback)
			r.Post("/feedback/read", adminH.MarkFeedbackRead)
			r.Get("/random/sessions", adminH.RandomSessions)
			r.Delete("/random/sessions", adminH.DeleteEndedRandomSessions)
			r.Get("/random/sessions/{id}", adminH.RandomSession)
			r.Delete("/random/sessions/{id}", adminH.DeleteRandomSession)
			r.Post("/app-version", adminH.SetAppVersion)
		})
	})

	serveFrontend(r, cfg.StaticDir)
	return r
}

func StartJobs(ctx context.Context, adminSvc *service.AdminService, adminRT *service.AdminRealtime, randomSvc *service.RandomService, hub *ws.Hub, randomHub *ws.RandomHub) {
	go hub.Run(ctx)
	go recordOnlineSnapshots(ctx, adminSvc, hub)
	go pruneRandomQueue(ctx, randomSvc, randomHub, adminRT.NotifyRandomStats)
}

func rateLimitByIP(requests int, window time.Duration) func(http.Handler) http.Handler {
	return httprate.Limit(requests, window,
		httprate.WithKeyFuncs(httprate.KeyByRealIP),
		httprate.WithLimitHandler(tooManyRequests),
	)
}

func rateLimitByUser(requests int, window time.Duration) func(http.Handler) http.Handler {
	return httprate.Limit(requests, window,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			if u, ok := handler.UserFromContext(r.Context()); ok {
				return "user:" + strconv.FormatInt(u.ID, 10), nil
			}
			return httprate.KeyByRealIP(r)
		}),
		httprate.WithLimitHandler(tooManyRequests),
	)
}

func rateLimitByGuest(requests int, window time.Duration) func(http.Handler) http.Handler {
	return httprate.Limit(requests, window,
		httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
			if id, ok := handler.GuestFromContext(r.Context()); ok {
				return "guest:" + id, nil
			}
			return httprate.KeyByRealIP(r)
		}),
		httprate.WithLimitHandler(tooManyRequests),
	)
}

func tooManyRequests(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte(`{"error":"too many requests"}`))
}

func recordOnlineSnapshots(ctx context.Context, svc *service.AdminService, hub *ws.Hub) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			snapCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := svc.RecordOnline(snapCtx, len(hub.OnlineUserIDs())); err != nil {
				log.Printf("online snapshot failed: %v", err)
			}
			cancel()
		}
	}
}

func pruneRandomQueue(ctx context.Context, svc *service.RandomService, hub *ws.RandomHub, notify func()) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	startup := true
	run := func() {
		now := time.Now()
		pruneCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()

		local := hub.ConnectedIDs()
		if err := svc.TouchConnections(pruneCtx, local); err != nil {
			log.Printf("random touch connections failed: %v", err)
		}
		staleBefore := now.Add(-2 * randomReconnectGrace)
		if _, err := svc.PruneStaleConnections(pruneCtx, staleBefore); err != nil {
			log.Printf("random stale connections prune failed: %v", err)
		}

		connected, err := svc.ListFreshConnections(pruneCtx, staleBefore)
		if err != nil {
			log.Printf("random list connections failed: %v", err)
			connected = local
		}

		queueCutoff := now.Add(-randomReconnectGrace)
		if err := svc.PruneQueue(pruneCtx, connected, queueCutoff); err != nil {
			log.Printf("random queue prune failed: %v", err)
		}

		idleBefore := now.Add(-randomReconnectGrace)
		if startup {
			idleBefore = now
			startup = false
		}
		n, err := svc.PruneAbandonedSessions(pruneCtx, connected, idleBefore)
		if err != nil {
			log.Printf("random session prune failed: %v", err)
		} else if n > 0 {
			log.Printf("random session prune: ended %d abandoned active session(s)", n)
		}
		if notify != nil {
			notify()
		}
	}
	run()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func serveFrontend(r *chi.Mux, publicDir string) {
	indexPath := filepath.Join(publicDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		log.Printf("Frontend files not found in %s; API-only mode", publicDir)
		return
	}

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") || strings.HasPrefix(req.URL.Path, "/ws") {
			http.NotFound(w, req)
			return
		}

		cleanPath := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
		filePath := filepath.Join(publicDir, filepath.FromSlash(cleanPath))
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			http.ServeFile(w, req, filePath)
			return
		}

		http.ServeFile(w, req, indexPath)
	})
}

func RandomReconnectGrace() time.Duration {
	return randomReconnectGrace
}
