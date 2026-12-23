package repository

import (
	"context"
	"errors"

	"chat.com/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AnnouncementRepository struct {
	db *pgxpool.Pool
}

type AnnouncementRepo interface {
	CreateAnnouncement(ctx context.Context, createdBy int64, text string) (domain.Announcement, error)
	ListAnnouncements(ctx context.Context, limit int) ([]domain.Announcement, error)
	PendingAnnouncements(ctx context.Context, userID int64) ([]domain.Announcement, error)
	AckAnnouncement(ctx context.Context, userID, announcementID int64) error
	CreateFeedback(ctx context.Context, userID int64, text string) (domain.Feedback, error)
	ListFeedback(ctx context.Context, limit int) ([]domain.Feedback, error)
	UnreadFeedbackCount(ctx context.Context, userID int64) (int, error)
	MarkFeedbackRead(ctx context.Context, userID, lastID int64) error
	HeadIDs(ctx context.Context) ([]int64, error)
}

func NewAnnouncementRepository(pool *pgxpool.Pool) *AnnouncementRepository {
	return &AnnouncementRepository{db: pool}
}

func (r *AnnouncementRepository) CreateAnnouncement(ctx context.Context, createdBy int64, text string) (domain.Announcement, error) {
	var a domain.Announcement
	err := r.db.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO announcements (text, created_by)
			VALUES ($2, $1)
			RETURNING id, text, created_by, created_at
		), acked AS (
			UPDATE users
			SET last_announcement_id = GREATEST(last_announcement_id, (SELECT id FROM inserted))
			WHERE id = $1
		)
		SELECT i.id, i.text, COALESCE(u.username, ''), i.created_at
		FROM inserted i
		LEFT JOIN users u ON u.id = i.created_by
	`, createdBy, text).Scan(&a.ID, &a.Text, &a.CreatedBy, &a.CreatedAt)
	return a, err
}

func (r *AnnouncementRepository) ListAnnouncements(ctx context.Context, limit int) ([]domain.Announcement, error) {
	return r.queryAnnouncements(ctx, `
		SELECT a.id, a.text, COALESCE(u.username, ''), a.created_at
		FROM announcements a
		LEFT JOIN users u ON u.id = a.created_by
		ORDER BY a.id DESC
		LIMIT $1
	`, limit)
}

func (r *AnnouncementRepository) PendingAnnouncements(ctx context.Context, userID int64) ([]domain.Announcement, error) {
	return r.queryAnnouncements(ctx, `
		SELECT a.id, a.text, COALESCE(c.username, ''), a.created_at
		FROM announcements a
		JOIN users me ON me.id = $1
		LEFT JOIN users c ON c.id = a.created_by
		WHERE a.id > me.last_announcement_id
		ORDER BY a.id
	`, userID)
}

func (r *AnnouncementRepository) AckAnnouncement(ctx context.Context, userID, announcementID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE users
		SET last_announcement_id = GREATEST(last_announcement_id, $2)
		WHERE id = $1
		  AND EXISTS (SELECT 1 FROM announcements WHERE id = $2)
	`, userID, announcementID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AnnouncementRepository) queryAnnouncements(ctx context.Context, q string, args ...any) ([]domain.Announcement, error) {
	list := make([]domain.Announcement, 0)
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return list, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a domain.Announcement
		if err := rows.Scan(&a.ID, &a.Text, &a.CreatedBy, &a.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (r *AnnouncementRepository) CreateFeedback(ctx context.Context, userID int64, text string) (domain.Feedback, error) {
	var f domain.Feedback
	err := r.db.QueryRow(ctx, `
		WITH inserted AS (
			INSERT INTO feedback (user_id, text)
			VALUES ($1, $2)
			RETURNING id, user_id, text, created_at
		)
		SELECT i.id, COALESCE(u.username, ''), i.text, i.created_at
		FROM inserted i
		LEFT JOIN users u ON u.id = i.user_id
	`, userID, text).Scan(&f.ID, &f.Username, &f.Text, &f.CreatedAt)
	return f, err
}

func (r *AnnouncementRepository) ListFeedback(ctx context.Context, limit int) ([]domain.Feedback, error) {
	list := make([]domain.Feedback, 0)
	rows, err := r.db.Query(ctx, `
		SELECT f.id, COALESCE(u.username, ''), f.text, f.created_at
		FROM feedback f
		LEFT JOIN users u ON u.id = f.user_id
		ORDER BY f.id DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f domain.Feedback
		if err := rows.Scan(&f.ID, &f.Username, &f.Text, &f.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

func (r *AnnouncementRepository) UnreadFeedbackCount(ctx context.Context, userID int64) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM feedback f
		JOIN users me ON me.id = $1
		WHERE f.id > me.last_feedback_id
	`, userID).Scan(&n)
	return n, err
}

func (r *AnnouncementRepository) MarkFeedbackRead(ctx context.Context, userID, lastID int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users
		SET last_feedback_id = GREATEST(last_feedback_id, LEAST($2, (SELECT COALESCE(MAX(id), 0) FROM feedback)))
		WHERE id = $1
	`, userID, lastID)
	return err
}

func (r *AnnouncementRepository) HeadIDs(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Query(ctx, `SELECT id FROM users WHERE role = $1`, domain.RoleHead)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
