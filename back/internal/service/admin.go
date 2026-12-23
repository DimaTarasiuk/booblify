package service

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"chat.com/internal/domain"
	"chat.com/internal/repository"
)

var (
	ErrCannotModerate      = errors.New("cannot moderate this user")
	ErrAnnouncementInvalid = errors.New("invalid announcement")
	ErrFeedbackInvalid     = errors.New("invalid feedback")
	ErrAppVersionInvalid   = errors.New("invalid app version")
	ErrStatsDetailInvalid  = errors.New("invalid stats detail kind")
)

const (
	maxAnnouncementLen = 2000
	maxFeedbackLen     = 2000
	registrationsDays  = 30
	registrationsLimit = 1000
)

type AdminService struct {
	users      repository.UserRepo
	moderation repository.ModerationRepo
	stats      repository.StatsRepo
	announce   repository.AnnouncementRepo
	app        repository.AppVersionRepo

	mu         sync.RWMutex
	appVersion domain.AppVersion
}

func NewAdminService(
	users repository.UserRepo,
	moderation repository.ModerationRepo,
	stats repository.StatsRepo,
	announce repository.AnnouncementRepo,
	app repository.AppVersionRepo,
) *AdminService {
	s := &AdminService{
		users:      users,
		moderation: moderation,
		stats:      stats,
		announce:   announce,
		app:        app,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if v, err := app.GetAppVersion(ctx); err == nil {
		s.appVersion = v
	}
	return s
}

func (s *AdminService) AppVersion() domain.AppVersion {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.appVersion
}

func (s *AdminService) AppUpdatePayload() map[string]any {
	v := s.AppVersion()
	if v.Build <= 0 || v.ApkURL == "" {
		return nil
	}
	return map[string]any{
		"build":   v.Build,
		"version": v.Version,
		"apk_url": v.ApkURL,
	}
}

func (s *AdminService) GetAppVersion(ctx context.Context) (domain.AppVersion, error) {
	v, err := s.app.GetAppVersion(ctx)
	if err != nil {
		return domain.AppVersion{}, mapRepoErr(err)
	}
	s.mu.Lock()
	s.appVersion = v
	s.mu.Unlock()
	return v, nil
}

func (s *AdminService) SetAppVersion(ctx context.Context, build int, version, apkURL string) (domain.AppVersion, error) {
	version = strings.TrimSpace(version)
	apkURL = strings.TrimSpace(apkURL)
	if build <= 0 || version == "" || apkURL == "" {
		return domain.AppVersion{}, ErrAppVersionInvalid
	}
	if u, err := url.ParseRequestURI(apkURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return domain.AppVersion{}, ErrAppVersionInvalid
	}
	v := domain.AppVersion{Build: build, Version: version, ApkURL: apkURL}
	if err := s.app.SetAppVersion(ctx, v); err != nil {
		return domain.AppVersion{}, mapRepoErr(err)
	}
	s.mu.Lock()
	s.appVersion = v
	s.mu.Unlock()
	return v, nil
}

func (s *AdminService) UserCard(ctx context.Context, username string) (domain.UserCard, error) {
	u, err := s.users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return domain.UserCard{}, mapRepoErr(err)
	}
	chats, messages, err := s.moderation.UserCounts(ctx, u.ID)
	if err != nil {
		return domain.UserCard{}, mapRepoErr(err)
	}
	return domain.UserCard{
		User:          u,
		ChatsCount:    chats,
		MessagesCount: messages,
	}, nil
}

func (s *AdminService) moderationTarget(ctx context.Context, actorID int64, username string) (domain.User, error) {
	target, err := s.users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return domain.User{}, mapRepoErr(err)
	}
	if target.ID == actorID || target.Role == domain.RoleHead {
		return domain.User{}, ErrCannotModerate
	}
	return target, nil
}

func (s *AdminService) Ban(ctx context.Context, actorID int64, username, reason string) (domain.User, error) {
	target, err := s.moderationTarget(ctx, actorID, username)
	if err != nil {
		return domain.User{}, err
	}
	if err := s.moderation.Ban(ctx, target.ID, strings.TrimSpace(reason)); err != nil {
		return domain.User{}, mapRepoErr(err)
	}
	user, err := s.users.GetByID(ctx, target.ID)
	return user, mapRepoErr(err)
}

func (s *AdminService) Unban(ctx context.Context, actorID int64, username string) (domain.User, error) {
	target, err := s.moderationTarget(ctx, actorID, username)
	if err != nil {
		return domain.User{}, err
	}
	if err := s.moderation.Unban(ctx, target.ID); err != nil {
		return domain.User{}, mapRepoErr(err)
	}
	user, err := s.users.GetByID(ctx, target.ID)
	return user, mapRepoErr(err)
}

func (s *AdminService) Kick(ctx context.Context, actorID int64, username string) (domain.User, error) {
	target, err := s.moderationTarget(ctx, actorID, username)
	if err != nil {
		return domain.User{}, err
	}
	if err := s.moderation.RevokeSessions(ctx, target.ID); err != nil {
		return domain.User{}, mapRepoErr(err)
	}
	return target, nil
}

func (s *AdminService) SetRole(ctx context.Context, actorRole, targetUsername, newRole string) (domain.User, error) {
	if actorRole != domain.RoleHead {
		return domain.User{}, ErrForbidden
	}

	newRole = strings.TrimSpace(newRole)
	if newRole != domain.RoleUser && newRole != domain.RoleAdmin {
		return domain.User{}, ErrInvalidRole
	}

	targetUsername = strings.TrimSpace(targetUsername)
	if targetUsername == "" {
		return domain.User{}, ErrInvalidRole
	}

	target, err := s.users.GetByUsername(ctx, targetUsername)
	if err != nil {
		return domain.User{}, mapRepoErr(err)
	}
	if target.Role == domain.RoleHead {
		return domain.User{}, ErrCannotChangeHead
	}

	user, err := s.users.UpdateRole(ctx, targetUsername, newRole)
	return user, mapRepoErr(err)
}

func (s *AdminService) ListAllUsers(ctx context.Context, actorRole string) ([]domain.User, error) {
	if actorRole != domain.RoleHead {
		return nil, ErrForbidden
	}
	users, err := s.users.ListAll(ctx)
	return users, mapRepoErr(err)
}

func (s *AdminService) Stats(ctx context.Context, onlineUserIDs []int64, randomConnected []string) (domain.Stats, error) {
	stats, err := s.stats.Stats(ctx, onlineUserIDs, randomConnected)
	return stats, mapRepoErr(err)
}

func (s *AdminService) StatsDetail(ctx context.Context, kind, platform string, onlineUserIDs []int64, randomConnected []string) ([]domain.StatsPerson, error) {
	var (
		list []domain.StatsPerson
		err  error
	)
	switch kind {
	case "online":
		list, err = s.stats.UsersByIDs(ctx, onlineUserIDs)
	case "registrations_today":
		list, err = s.stats.RegistrationsList(ctx, true, 200)
	case "registrations_total":
		list, err = s.stats.RegistrationsList(ctx, false, 200)
	case "logins_today":
		list, err = s.stats.LoginsTodayList(ctx, platform, 200)
	case "logins_platform", "logins_total":
		list, err = s.stats.LoginsPlatformList(ctx, platform, 200)
	case "opens_today":
		list, err = s.stats.OpensList(ctx, true, 200)
	case "opens_total":
		list, err = s.stats.OpensList(ctx, false, 200)
	case "messages_today":
		list, err = s.stats.TopMessagers(ctx, true, 50)
	case "messages_total":
		list, err = s.stats.TopMessagers(ctx, false, 50)
	case "random_waiting":
		list, err = s.stats.RandomWaitingList(ctx, randomConnected, 200)
	case "random_online", "random_total":
		list, err = s.stats.RandomLiveList(ctx, randomConnected, 200)
	default:
		return nil, ErrStatsDetailInvalid
	}
	return list, mapRepoErr(err)
}

func (s *AdminService) RecentRegistrations(ctx context.Context) ([]domain.Registration, error) {
	list, err := s.stats.RecentRegistrations(ctx, registrationsDays, registrationsLimit)
	return list, mapRepoErr(err)
}

func (s *AdminService) RecordOnline(ctx context.Context, count int) error {
	return mapRepoErr(s.stats.InsertOnlineSnapshot(ctx, count))
}

func (s *AdminService) CreateAnnouncement(ctx context.Context, actorID int64, text string) (domain.Announcement, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxAnnouncementLen {
		return domain.Announcement{}, ErrAnnouncementInvalid
	}
	ann, err := s.announce.CreateAnnouncement(ctx, actorID, text)
	return ann, mapRepoErr(err)
}

func (s *AdminService) ListAnnouncements(ctx context.Context) ([]domain.Announcement, error) {
	list, err := s.announce.ListAnnouncements(ctx, 50)
	return list, mapRepoErr(err)
}

func (s *AdminService) PendingAnnouncements(ctx context.Context, userID int64) ([]domain.Announcement, error) {
	list, err := s.announce.PendingAnnouncements(ctx, userID)
	return list, mapRepoErr(err)
}

func (s *AdminService) AckAnnouncement(ctx context.Context, userID, announcementID int64) error {
	return mapRepoErr(s.announce.AckAnnouncement(ctx, userID, announcementID))
}

func (s *AdminService) CreateFeedback(ctx context.Context, userID int64, text string) (domain.Feedback, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxFeedbackLen {
		return domain.Feedback{}, ErrFeedbackInvalid
	}
	fb, err := s.announce.CreateFeedback(ctx, userID, text)
	return fb, mapRepoErr(err)
}

func (s *AdminService) ListFeedback(ctx context.Context) ([]domain.Feedback, error) {
	list, err := s.announce.ListFeedback(ctx, 200)
	return list, mapRepoErr(err)
}

func (s *AdminService) UnreadFeedbackCount(ctx context.Context, userID int64) (int, error) {
	n, err := s.announce.UnreadFeedbackCount(ctx, userID)
	return n, mapRepoErr(err)
}

func (s *AdminService) MarkFeedbackRead(ctx context.Context, userID, lastID int64) error {
	return mapRepoErr(s.announce.MarkFeedbackRead(ctx, userID, lastID))
}

func (s *AdminService) FeedbackReaders(ctx context.Context) ([]int64, error) {
	ids, err := s.announce.HeadIDs(ctx)
	return ids, mapRepoErr(err)
}
