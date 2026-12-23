package repository

import (
	"context"
	"errors"

	"chat.com/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AppVersionRepository struct {
	db *pgxpool.Pool
}

type AppVersionRepo interface {
	GetAppVersion(ctx context.Context) (domain.AppVersion, error)
	SetAppVersion(ctx context.Context, v domain.AppVersion) error
}

func NewAppVersionRepository(pool *pgxpool.Pool) *AppVersionRepository {
	return &AppVersionRepository{db: pool}
}

func (r *AppVersionRepository) GetAppVersion(ctx context.Context) (domain.AppVersion, error) {
	var v domain.AppVersion
	err := r.db.QueryRow(ctx, `
		SELECT build, version, apk_url FROM app_version WHERE id = 1
	`).Scan(&v.Build, &v.Version, &v.ApkURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AppVersion{}, nil
	}
	return v, err
}

func (r *AppVersionRepository) SetAppVersion(ctx context.Context, v domain.AppVersion) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO app_version (id, build, version, apk_url, updated_at)
		VALUES (1, $1, $2, $3, NOW())
		ON CONFLICT (id) DO UPDATE SET
			build = EXCLUDED.build,
			version = EXCLUDED.version,
			apk_url = EXCLUDED.apk_url,
			updated_at = NOW()
	`, v.Build, v.Version, v.ApkURL)
	return err
}
