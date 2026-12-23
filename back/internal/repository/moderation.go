package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ModerationRepository struct {
	db *pgxpool.Pool
}

type ModerationRepo interface {
	UserCounts(ctx context.Context, userID int64) (chats int, messages int, err error)
	Ban(ctx context.Context, userID int64, reason string) error
	Unban(ctx context.Context, userID int64) error
	RevokeSessions(ctx context.Context, userID int64) error
}

func NewModerationRepository(pool *pgxpool.Pool) *ModerationRepository {
	return &ModerationRepository{db: pool}
}

func (r *ModerationRepository) UserCounts(ctx context.Context, userID int64) (int, int, error) {
	var chats, messages int
	err := r.db.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*)::int FROM conversations WHERE initiator_id = $1 OR recipient_id = $1),
		  (SELECT COUNT(*)::int FROM messages WHERE user_id = $1)
	`, userID).Scan(&chats, &messages)
	return chats, messages, err
}

func (r *ModerationRepository) Ban(ctx context.Context, userID int64, reason string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE users
		SET banned_at = NOW(), ban_reason = $2, sessions_revoked_at = NOW()
		WHERE id = $1
	`, userID, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModerationRepository) Unban(ctx context.Context, userID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE users
		SET banned_at = NULL, ban_reason = ''
		WHERE id = $1
	`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ModerationRepository) RevokeSessions(ctx context.Context, userID int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE users SET sessions_revoked_at = NOW() WHERE id = $1
	`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
