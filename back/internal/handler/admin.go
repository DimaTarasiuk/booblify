package handler

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"chat.com/internal/domain"
	"chat.com/internal/service"
	"github.com/go-chi/chi/v5"
)

type AdminHandler struct {
	svc    *service.AdminService
	rt     *service.AdminRealtime
	random *service.RandomService
}

func NewAdmin(svc *service.AdminService, rt *service.AdminRealtime, random *service.RandomService) *AdminHandler {
	return &AdminHandler{svc: svc, rt: rt, random: random}
}

func writeModerationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	case errors.Is(err, service.ErrCannotModerate):
		writeError(w, http.StatusForbidden, "cannot moderate this user")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func (h *AdminHandler) UserCard(w http.ResponseWriter, r *http.Request) {
	card, err := h.rt.UserCard(r.Context(), chi.URLParam(r, "username"))
	if err != nil {
		writeModerationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, card)
}

type banRequest struct {
	Reason string `json:"reason"`
}

func (h *AdminHandler) Ban(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFromContext(r.Context())
	var req banRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	user, err := h.rt.Ban(r.Context(), actor.ID, chi.URLParam(r, "username"), req.Reason)
	if err != nil {
		writeModerationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *AdminHandler) Unban(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFromContext(r.Context())
	user, err := h.svc.Unban(r.Context(), actor.ID, chi.URLParam(r, "username"))
	if err != nil {
		writeModerationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *AdminHandler) Kick(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFromContext(r.Context())
	if err := h.rt.Kick(r.Context(), actor.ID, chi.URLParam(r, "username")); err != nil {
		writeModerationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type setRoleRequest struct {
	Username string `json:"username"`
	Role     string `json:"role"`
}

func (h *AdminHandler) SetRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req setRoleRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	user, err := h.svc.SetRole(r.Context(), actor.Role, req.Username, req.Role)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, service.ErrInvalidRole):
			writeError(w, http.StatusBadRequest, "invalid role")
		case errors.Is(err, service.ErrCannotChangeHead):
			writeError(w, http.StatusForbidden, "cannot change head role")
		case errors.Is(err, service.ErrNotFound):
			writeError(w, http.StatusNotFound, "user not found")
		default:
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *AdminHandler) ListAllUsers(w http.ResponseWriter, r *http.Request) {
	actor, ok := UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	users, err := h.rt.ListAllUsers(r.Context(), actor.Role)
	if err != nil {
		if errors.Is(err, service.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *AdminHandler) NotifyRandomStats() {
	if h != nil && h.rt != nil {
		h.rt.NotifyRandomStats()
	}
}

func (h *AdminHandler) Stats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.rt.Stats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *AdminHandler) StatsDetail(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	list, err := h.rt.StatsDetail(r.Context(), kind, platform)
	if err != nil {
		if errors.Is(err, service.ErrStatsDetailInvalid) {
			writeError(w, http.StatusBadRequest, "invalid kind")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AdminHandler) Registrations(w http.ResponseWriter, r *http.Request) {
	regs, err := h.svc.RecentRegistrations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, regs)
}

type announcementRequest struct {
	Text string `json:"text"`
}

func (h *AdminHandler) CreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor, _ := UserFromContext(r.Context())
	var req announcementRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	a, err := h.rt.CreateAnnouncement(r.Context(), actor.ID, req.Text)
	if err != nil {
		if errors.Is(err, service.ErrAnnouncementInvalid) {
			writeError(w, http.StatusBadRequest, "invalid announcement")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (h *AdminHandler) ListAnnouncements(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListAnnouncements(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AdminHandler) PendingAnnouncements(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	list, err := h.svc.PendingAnnouncements(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AdminHandler) AckAnnouncement(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := h.svc.AckAnnouncement(r.Context(), user.ID, id); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type feedbackRequest struct {
	Text string `json:"text"`
}

func (h *AdminHandler) CreateFeedback(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	var req feedbackRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	f, err := h.rt.CreateFeedback(r.Context(), user.ID, req.Text)
	if err != nil {
		if errors.Is(err, service.ErrFeedbackInvalid) {
			writeError(w, http.StatusBadRequest, "invalid feedback")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (h *AdminHandler) ListFeedback(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListFeedback(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AdminHandler) UnreadFeedback(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	n, err := h.svc.UnreadFeedbackCount(r.Context(), user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n})
}

type feedbackReadRequest struct {
	LastID int64 `json:"last_id"`
}

func (h *AdminHandler) MarkFeedbackRead(w http.ResponseWriter, r *http.Request) {
	user, _ := UserFromContext(r.Context())
	var req feedbackReadRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.LastID <= 0 {
		writeError(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := h.svc.MarkFeedbackRead(r.Context(), user.ID, req.LastID); err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandler) RandomSessions(w http.ResponseWriter, r *http.Request) {
	if h.random == nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "all"
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	beforeID, _ := strconv.ParseInt(r.URL.Query().Get("before_id"), 10, 64)
	list, err := h.random.ListSessionsAdmin(r.Context(), status, limit, beforeID)
	if err != nil {
		if errors.Is(err, service.ErrInvalidPrefs) {
			writeError(w, http.StatusBadRequest, "invalid status")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

type randomSessionDetailResponse struct {
	Session  domain.RandomSessionAdmin `json:"session"`
	Messages []domain.RandomMessage    `json:"messages"`
}

func (h *AdminHandler) RandomSession(w http.ResponseWriter, r *http.Request) {
	if h.random == nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad request")
		return
	}
	sess, messages, err := h.random.GetSessionAdmin(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, randomSessionDetailResponse{Session: sess, Messages: messages})
}

func (h *AdminHandler) DeleteRandomSession(w http.ResponseWriter, r *http.Request) {
	if h.random == nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := h.random.DeleteEndedSession(r.Context(), id); err != nil {
		switch {
		case errors.Is(err, service.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, service.ErrConflict):
			writeError(w, http.StatusConflict, "session active")
		default:
			writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *AdminHandler) DeleteEndedRandomSessions(w http.ResponseWriter, r *http.Request) {
	if h.random == nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	n, err := h.random.DeleteAllEndedSessions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "deleted": n})
}

func (h *AdminHandler) GetAppVersion(w http.ResponseWriter, r *http.Request) {
	v := h.svc.AppVersion()
	writeJSON(w, http.StatusOK, v)
}

type appVersionRequest struct {
	Build   int    `json:"build"`
	Version string `json:"version"`
	ApkURL  string `json:"apk_url"`
}

func (h *AdminHandler) SetAppVersion(w http.ResponseWriter, r *http.Request) {
	var req appVersionRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	v, err := h.rt.SetAppVersion(r.Context(), req.Build, req.Version, req.ApkURL)
	if err != nil {
		if errors.Is(err, service.ErrAppVersionInvalid) {
			writeError(w, http.StatusBadRequest, "invalid app version")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func appVersionTokenEqual(got, want string) bool {
	if want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func (h *AdminHandler) AppVersionAuth(auth *AuthHandler, token string) func(http.Handler) http.Handler {
	token = strings.TrimSpace(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			raw := strings.TrimPrefix(header, "Bearer ")
			if appVersionTokenEqual(raw, token) {
				next.ServeHTTP(w, r)
				return
			}
			if auth == nil {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			authUser, status, msg := auth.authenticate(r.Context(), raw)
			if status != 0 {
				writeError(w, status, msg)
				return
			}
			if !service.CanAccessAdmin(authUser.Role) {
				writeError(w, http.StatusForbidden, "forbidden")
				return
			}
			ctx := context.WithValue(r.Context(), userKey, authUser)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
