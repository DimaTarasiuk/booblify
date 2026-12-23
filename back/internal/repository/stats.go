package repository

import (
	"context"
	"time"

	"chat.com/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type StatsRepository struct {
	db *pgxpool.Pool
}

type StatsRepo interface {
	Stats(ctx context.Context, onlineUserIDs []int64, randomConnected []string) (domain.Stats, error)
	UsersByIDs(ctx context.Context, ids []int64) ([]domain.StatsPerson, error)
	RegistrationsList(ctx context.Context, todayOnly bool, limit int) ([]domain.StatsPerson, error)
	LoginsTodayList(ctx context.Context, platform string, limit int) ([]domain.StatsPerson, error)
	LoginsPlatformList(ctx context.Context, platform string, limit int) ([]domain.StatsPerson, error)
	OpensList(ctx context.Context, todayOnly bool, limit int) ([]domain.StatsPerson, error)
	TopMessagers(ctx context.Context, todayOnly bool, limit int) ([]domain.StatsPerson, error)
	RandomWaitingList(ctx context.Context, connected []string, limit int) ([]domain.StatsPerson, error)
	RandomLiveList(ctx context.Context, connected []string, limit int) ([]domain.StatsPerson, error)
	RecentRegistrations(ctx context.Context, days, limit int) ([]domain.Registration, error)
	InsertOnlineSnapshot(ctx context.Context, count int) error
}

func NewStatsRepository(pool *pgxpool.Pool) *StatsRepository {
	return &StatsRepository{db: pool}
}

const todayStartSQL = `(date_trunc('day', NOW() AT TIME ZONE 'Europe/Kyiv') AT TIME ZONE 'Europe/Kyiv')`

func (r *StatsRepository) Stats(ctx context.Context, onlineUserIDs []int64, randomConnected []string) (domain.Stats, error) {
	var s domain.Stats
	s.OnlineNow = len(onlineUserIDs)
	if randomConnected == nil {
		randomConnected = []string{}
	}

	err := r.db.QueryRow(ctx, `
		SELECT
		  COUNT(*)::int,
		  COUNT(*) FILTER (WHERE created_at >= `+todayStartSQL+`)::int
		FROM users
	`).Scan(&s.Registrations.Total, &s.Registrations.Today)
	if err != nil {
		return domain.Stats{}, err
	}

	err = r.db.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE created_at >= `+todayStartSQL+`)::int,
		  COUNT(*)::int,
		  COALESCE(
		    ROUND(
		      (COUNT(*)::numeric) / GREATEST(
		        1,
		        ((CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv')::date
		          - (MIN(created_at) AT TIME ZONE 'Europe/Kyiv')::date
		          + 1)
		      ),
		      1
		    ),
		    0
		  )::float8,
		  COALESCE(
		    ROUND(
		      (COUNT(*)::numeric) / GREATEST(
		        1,
		        (
		          (EXTRACT(YEAR FROM (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv'))::int * 12
		            + EXTRACT(MONTH FROM (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv'))::int)
		          - (EXTRACT(YEAR FROM (MIN(created_at) AT TIME ZONE 'Europe/Kyiv'))::int * 12
		            + EXTRACT(MONTH FROM (MIN(created_at) AT TIME ZONE 'Europe/Kyiv'))::int)
		          + 1
		        )
		      ),
		      1
		    ),
		    0
		  )::float8,
		  COALESCE(SUM(
		    CASE WHEN created_at >= `+todayStartSQL+`
		      THEN octet_length(COALESCE(message_content, ''))
		      ELSE 0
		    END
		  ), 0)::bigint,
		  COALESCE(SUM(octet_length(COALESCE(message_content, ''))), 0)::bigint
		FROM messages
	`).Scan(
		&s.Messages.Today, &s.Messages.Total,
		&s.Messages.AvgDay, &s.Messages.AvgMonth,
		&s.Messages.BytesToday, &s.Messages.BytesTotal,
	)
	if err != nil {
		return domain.Stats{}, err
	}

	if err := r.fillPlatformLogins(ctx, &s.LoginsToday, true); err != nil {
		return domain.Stats{}, err
	}
	if err := r.fillPlatformLogins(ctx, &s.LoginsTotal, false); err != nil {
		return domain.Stats{}, err
	}

	err = r.db.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE opened_at >= `+todayStartSQL+`)::int,
		  COUNT(*)::int
		FROM user_app_opens
	`).Scan(&s.Opens.Today, &s.Opens.Total)
	if err != nil {
		return domain.Stats{}, err
	}

	var chatting int
	err = r.db.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*)::int FROM random.queue
		   WHERE guest_id::text = ANY($1::text[])),
		  (SELECT COUNT(*)::int FROM (
		     SELECT guest_a::text AS id FROM random.sessions WHERE status = 'active'
		     UNION
		     SELECT guest_b::text FROM random.sessions WHERE status = 'active'
		   ) chatting
		   WHERE id = ANY($1::text[]))
	`, randomConnected).Scan(&s.Random.Waiting, &chatting)
	if err != nil {
		return domain.Stats{}, err
	}
	s.Random.OnlineNow = s.Random.Waiting + chatting
	s.Random.Total = s.Random.OnlineNow
	return s, nil
}

func (r *StatsRepository) fillPlatformLogins(ctx context.Context, dest *domain.LoginsToday, todayOnly bool) error {
	var rows pgx.Rows
	var err error
	if todayOnly {
		rows, err = r.db.Query(ctx, `
			SELECT platform, COUNT(DISTINCT user_id)::int
			FROM user_platform_days
			WHERE day = (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv')::date
			GROUP BY platform
		`)
	} else {
		rows, err = r.db.Query(ctx, `
			SELECT platform, COUNT(DISTINCT user_id)::int
			FROM user_platform_days
			GROUP BY platform
		`)
	}
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var platform string
		var count int
		if err := rows.Scan(&platform, &count); err != nil {
			return err
		}
		switch platform {
		case "web":
			dest.Web = count
		case "pwa-ios":
			dest.PWAIOS = count
		case "pwa-android":
			dest.PWAAndroid = count
		case "ios":
			dest.IOS = count
		case "android":
			dest.Android = count
		case "windows":
			dest.Windows = count
		case "mac":
			dest.Mac = count
		}
	}
	return rows.Err()
}

func scanRandomGuestRow(rows pgx.Rows, status string) (domain.StatsPerson, error) {
	var p domain.StatsPerson
	var ageMin, ageMax, seekAgeMin, seekAgeMax int
	if err := rows.Scan(
		&p.Gender, &ageMin, &ageMax,
		&p.SeekGender, &seekAgeMin, &seekAgeMax,
	); err != nil {
		return domain.StatsPerson{}, err
	}
	p.Age = domain.FormatAgeBand(ageMin, ageMax)
	p.SeekAge = domain.FormatAgeBand(seekAgeMin, seekAgeMax)
	p.Status = status
	return p, nil
}

func (r *StatsRepository) RandomWaitingList(ctx context.Context, connected []string, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if connected == nil {
		connected = []string{}
	}
	rows, err := r.db.Query(ctx, `
		SELECT g.gender, g.age_min, g.age_max, g.seek_gender, g.seek_age_min, g.seek_age_max
		FROM random.queue q
		JOIN random.guests g ON g.id = q.guest_id
		WHERE q.guest_id::text = ANY($1::text[])
		ORDER BY q.created_at
		LIMIT $2
	`, connected, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		p, err := scanRandomGuestRow(rows, "waiting")
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) RandomLiveList(ctx context.Context, connected []string, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if connected == nil {
		connected = []string{}
	}
	rows, err := r.db.Query(ctx, `
		SELECT gender, age_min, age_max, seek_gender, seek_age_min, seek_age_max, status
		FROM (
		  SELECT g.gender, g.age_min, g.age_max, g.seek_gender, g.seek_age_min, g.seek_age_max,
		         'waiting'::text AS status, q.created_at AS sort_at
		  FROM random.queue q
		  JOIN random.guests g ON g.id = q.guest_id
		  WHERE q.guest_id::text = ANY($1::text[])
		  UNION ALL
		  SELECT g.gender, g.age_min, g.age_max, g.seek_gender, g.seek_age_min, g.seek_age_max,
		         'chatting'::text AS status, s.created_at AS sort_at
		  FROM random.sessions s
		  JOIN random.guests g ON g.id IN (s.guest_a, s.guest_b)
		  WHERE s.status = 'active'
		    AND g.id::text = ANY($1::text[])
		) live
		ORDER BY status DESC, sort_at
		LIMIT $2
	`, connected, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		var p domain.StatsPerson
		var ageMin, ageMax, seekAgeMin, seekAgeMax int
		if err := rows.Scan(
			&p.Gender, &ageMin, &ageMax,
			&p.SeekGender, &seekAgeMin, &seekAgeMax,
			&p.Status,
		); err != nil {
			return nil, err
		}
		p.Age = domain.FormatAgeBand(ageMin, ageMax)
		p.SeekAge = domain.FormatAgeBand(seekAgeMin, seekAgeMax)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) UsersByIDs(ctx context.Context, ids []int64) ([]domain.StatsPerson, error) {
	if len(ids) == 0 {
		return []domain.StatsPerson{}, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT username, gender, last_seen_at
		FROM users
		WHERE id = ANY($1)
		ORDER BY username
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0, len(ids))
	for rows.Next() {
		var p domain.StatsPerson
		if err := rows.Scan(&p.Username, &p.Gender, &p.LastSeen); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) RegistrationsList(ctx context.Context, todayOnly bool, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `
		SELECT username, gender, created_at
		FROM users
	`
	if todayOnly {
		q += ` WHERE created_at >= ` + todayStartSQL
	}
	q += `
		ORDER BY created_at DESC
		LIMIT $1
	`
	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		var p domain.StatsPerson
		var created time.Time
		if err := rows.Scan(&p.Username, &p.Gender, &created); err != nil {
			return nil, err
		}
		p.CreatedAt = &created
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) LoginsTodayList(ctx context.Context, platform string, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	platform = domain.NormalizeClientPlatform(platform)
	var rows pgx.Rows
	var err error
	if platform != "" {
		rows, err = r.db.Query(ctx, `
			SELECT u.username, u.gender, d.platform
			FROM user_platform_days d
			JOIN users u ON u.id = d.user_id
			WHERE d.day = (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv')::date
			  AND d.platform = $1
			ORDER BY u.username
			LIMIT $2
		`, platform, limit)
	} else {
		rows, err = r.db.Query(ctx, `
			SELECT u.username, u.gender, d.platform
			FROM user_platform_days d
			JOIN users u ON u.id = d.user_id
			WHERE d.day = (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv')::date
			ORDER BY d.platform, u.username
			LIMIT $1
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		var p domain.StatsPerson
		if err := rows.Scan(&p.Username, &p.Gender, &p.Platform); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) LoginsPlatformList(ctx context.Context, platform string, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	platform = domain.NormalizeClientPlatform(platform)
	if platform == "" {
		return nil, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT u.username, u.gender, $1::text,
		       BOOL_OR(d.day = (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Kyiv')::date) AS is_today
		FROM user_platform_days d
		JOIN users u ON u.id = d.user_id
		WHERE d.platform = $1
		GROUP BY u.id, u.username, u.gender
		ORDER BY is_today DESC, u.username
		LIMIT $2
	`, platform, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		var p domain.StatsPerson
		if err := rows.Scan(&p.Username, &p.Gender, &p.Platform, &p.Today); err != nil {
			return nil, err
		}
		if p.Today {
			p.Status = "today"
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) OpensList(ctx context.Context, todayOnly bool, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `
		SELECT u.username, u.gender, o.platform, o.opened_at
		FROM user_app_opens o
		JOIN users u ON u.id = o.user_id
	`
	if todayOnly {
		q += ` WHERE o.opened_at >= ` + todayStartSQL
	}
	q += `
		ORDER BY o.opened_at DESC
		LIMIT $1
	`
	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		var p domain.StatsPerson
		var opened time.Time
		if err := rows.Scan(&p.Username, &p.Gender, &p.Platform, &opened); err != nil {
			return nil, err
		}
		p.CreatedAt = &opened
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) TopMessagers(ctx context.Context, todayOnly bool, limit int) ([]domain.StatsPerson, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := `
		SELECT u.username, u.gender, COUNT(*)::int
		FROM messages m
		JOIN users u ON u.id = m.user_id
	`
	if todayOnly {
		q += ` WHERE m.created_at >= ` + todayStartSQL
	}
	q += `
		GROUP BY u.id, u.username, u.gender
		ORDER BY 3 DESC, u.username
		LIMIT $1
	`
	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.StatsPerson, 0)
	for rows.Next() {
		var p domain.StatsPerson
		if err := rows.Scan(&p.Username, &p.Gender, &p.Messages); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *StatsRepository) RecentRegistrations(ctx context.Context, days, limit int) ([]domain.Registration, error) {
	rows, err := r.db.Query(ctx, `
		SELECT username, gender, created_at
		FROM users
		WHERE created_at >= NOW() - make_interval(days => $1)
		ORDER BY created_at DESC
		LIMIT $2
	`, days, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domain.Registration, 0)
	for rows.Next() {
		var reg domain.Registration
		if err := rows.Scan(&reg.Username, &reg.Gender, &reg.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, reg)
	}
	return out, rows.Err()
}

func (r *StatsRepository) InsertOnlineSnapshot(ctx context.Context, count int) error {
	if _, err := r.db.Exec(ctx, `
		INSERT INTO online_snapshots (taken_at, online_count)
		VALUES (NOW(), $1)
		ON CONFLICT (taken_at) DO NOTHING
	`, count); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, `
		DELETE FROM online_snapshots WHERE taken_at < NOW() - INTERVAL '30 days'
	`)
	return err
}
