package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"chat.com/internal/domain"
)

const randomConnectedTTL = 3 * time.Minute

type AdminHub interface {
	OnlineUserIDs() []int64
	IsOnline(userID int64) bool
	KickUser(userID int64, reason string)
	NotifyUser(userID int64, message []byte)
	BroadcastPresence(payload []byte)
	BroadcastPresenceHeads(payload []byte)
}

type AdminUserView struct {
	ID        int64      `json:"id"`
	Username  string     `json:"username"`
	Role      string     `json:"role"`
	Gender    string     `json:"gender"`
	Online    bool       `json:"online"`
	Banned    bool       `json:"banned"`
	LastSeen  *time.Time `json:"last_seen"`
	CreatedAt time.Time  `json:"created_at"`
}

type AdminRealtime struct {
	svc    *AdminService
	random *RandomService
	hub    AdminHub

	statsNotifyMu      sync.Mutex
	statsNotifyRunning bool
	statsNotifyPending bool
}

func NewAdminRealtime(svc *AdminService, random *RandomService, hub AdminHub) *AdminRealtime {
	return &AdminRealtime{svc: svc, random: random, hub: hub}
}

func (a *AdminRealtime) onlineIDs() []int64 {
	if a == nil || a.hub == nil {
		return nil
	}
	return a.hub.OnlineUserIDs()
}

func (a *AdminRealtime) randomConnected(ctx context.Context) []string {
	if a == nil || a.random == nil {
		return []string{}
	}
	ids, err := a.random.ListFreshConnections(ctx, time.Now().Add(-randomConnectedTTL))
	if err != nil {
		slog.Error("random connected list failed", "err", err)
		return []string{}
	}
	return ids
}

func (a *AdminRealtime) Stats(ctx context.Context) (domain.Stats, error) {
	return a.svc.Stats(ctx, a.onlineIDs(), a.randomConnected(ctx))
}

func (a *AdminRealtime) StatsDetail(ctx context.Context, kind, platform string) ([]domain.StatsPerson, error) {
	return a.svc.StatsDetail(ctx, kind, platform, a.onlineIDs(), a.randomConnected(ctx))
}

func (a *AdminRealtime) UserCard(ctx context.Context, username string) (domain.UserCard, error) {
	card, err := a.svc.UserCard(ctx, username)
	if err != nil {
		return domain.UserCard{}, err
	}
	if a.hub != nil {
		card.Online = a.hub.IsOnline(card.ID)
	}
	return card, nil
}

func (a *AdminRealtime) ListAllUsers(ctx context.Context, actorRole string) ([]AdminUserView, error) {
	users, err := a.svc.ListAllUsers(ctx, actorRole)
	if err != nil {
		return nil, err
	}
	onlineSet := map[int64]struct{}{}
	for _, id := range a.onlineIDs() {
		onlineSet[id] = struct{}{}
	}
	out := make([]AdminUserView, 0, len(users))
	for _, u := range users {
		_, online := onlineSet[u.ID]
		out = append(out, AdminUserView{
			ID:        u.ID,
			Username:  u.Username,
			Role:      u.Role,
			Gender:    u.Gender,
			Online:    online,
			Banned:    u.BannedAt != nil,
			LastSeen:  u.LastSeen,
			CreatedAt: u.CreatedAt,
		})
	}
	return out, nil
}

func (a *AdminRealtime) Ban(ctx context.Context, actorID int64, username, reason string) (domain.User, error) {
	user, err := a.svc.Ban(ctx, actorID, username, reason)
	if err != nil {
		return domain.User{}, err
	}
	if a.hub != nil {
		a.hub.KickUser(user.ID, "banned")
	}
	return user, nil
}

func (a *AdminRealtime) Kick(ctx context.Context, actorID int64, username string) error {
	user, err := a.svc.Kick(ctx, actorID, username)
	if err != nil {
		return err
	}
	if a.hub != nil {
		a.hub.KickUser(user.ID, "kicked")
	}
	return nil
}

func (a *AdminRealtime) CreateAnnouncement(ctx context.Context, actorID int64, text string) (domain.Announcement, error) {
	ann, err := a.svc.CreateAnnouncement(ctx, actorID, text)
	if err != nil {
		return domain.Announcement{}, err
	}
	if a.hub != nil {
		if payload, err := json.Marshal(map[string]any{
			"type":         "announcement",
			"announcement": ann,
		}); err == nil {
			a.hub.BroadcastPresence(payload)
		}
	}
	return ann, nil
}

func (a *AdminRealtime) CreateFeedback(ctx context.Context, userID int64, text string) (domain.Feedback, error) {
	fb, err := a.svc.CreateFeedback(ctx, userID, text)
	if err != nil {
		return domain.Feedback{}, err
	}
	a.notifyFeedback(ctx, fb)
	return fb, nil
}

func (a *AdminRealtime) notifyFeedback(ctx context.Context, f domain.Feedback) {
	if a.hub == nil {
		return
	}
	readers, err := a.svc.FeedbackReaders(ctx)
	if err != nil {
		slog.Error("feedback readers failed", "err", err)
		return
	}
	payload, err := json.Marshal(map[string]any{"type": "feedback", "feedback": f})
	if err != nil {
		return
	}
	for _, id := range readers {
		a.hub.NotifyUser(id, payload)
	}
}

func (a *AdminRealtime) SetAppVersion(ctx context.Context, build int, version, apkURL string) (domain.AppVersion, error) {
	v, err := a.svc.SetAppVersion(ctx, build, version, apkURL)
	if err != nil {
		return domain.AppVersion{}, err
	}
	if a.hub != nil {
		if payload, err := json.Marshal(map[string]any{
			"type":    "app_update",
			"build":   v.Build,
			"version": v.Version,
			"apk_url": v.ApkURL,
		}); err == nil {
			a.hub.BroadcastPresence(payload)
		}
	}
	return v, nil
}

func (a *AdminRealtime) NotifyRandomStats() {
	if a == nil || a.hub == nil || a.svc == nil {
		return
	}
	a.statsNotifyMu.Lock()
	if a.statsNotifyRunning {
		a.statsNotifyPending = true
		a.statsNotifyMu.Unlock()
		return
	}
	a.statsNotifyRunning = true
	a.statsNotifyMu.Unlock()
	go a.runRandomStatsNotify()
}

func (a *AdminRealtime) runRandomStatsNotify() {
	for {
		a.publishRandomStats()
		a.statsNotifyMu.Lock()
		if !a.statsNotifyPending {
			a.statsNotifyRunning = false
			a.statsNotifyMu.Unlock()
			return
		}
		a.statsNotifyPending = false
		a.statsNotifyMu.Unlock()
	}
}

func (a *AdminRealtime) publishRandomStats() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	stats, err := a.Stats(ctx)
	if err != nil {
		slog.Error("random stats publish failed", "err", err)
		return
	}
	payload, err := json.Marshal(map[string]any{
		"type":       "random_stats",
		"waiting":    stats.Random.Waiting,
		"online_now": stats.Random.OnlineNow,
		"total":      stats.Random.Total,
	})
	if err != nil {
		return
	}
	a.hub.BroadcastPresenceHeads(payload)
}
