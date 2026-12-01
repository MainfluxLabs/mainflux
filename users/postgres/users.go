// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	"github.com/MainfluxLabs/mainflux/pkg/domain"
	"github.com/MainfluxLabs/mainflux/pkg/errors"
	"github.com/MainfluxLabs/mainflux/users"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

var _ users.UserRepository = (*userRepository)(nil)

type userRepository struct {
	db dbutil.Database
}

// NewUserRepo instantiates a PostgreSQL implementation of user
// repository.
func NewUserRepo(db dbutil.Database) users.UserRepository {
	return &userRepository{
		db: db,
	}
}

func (ur userRepository) Save(ctx context.Context, user users.User) (string, error) {
	q := `INSERT INTO users (email, password, id, metadata, status) VALUES (:email, :password, :id, :metadata, :status) RETURNING id`
	if user.ID == "" || user.Email == "" {
		return "", dbutil.ErrMalformedEntity
	}

	dbu, err := toDBUser(user)
	if err != nil {
		return "", errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	row, err := ur.db.NamedQueryContext(ctx, q, dbu)

	if err != nil {
		pgErr, ok := err.(*pgconn.PgError)
		if ok {
			switch pgErr.Code {
			case pgerrcode.InvalidTextRepresentation:
				return "", errors.Wrap(dbutil.ErrMalformedEntity, err)
			case pgerrcode.UniqueViolation:
				return "", errors.Wrap(dbutil.ErrConflict, err)
			}
		}
		return "", errors.Wrap(dbutil.ErrCreateEntity, err)
	}

	defer row.Close()
	row.Next()
	var id string
	if err := row.Scan(&id); err != nil {
		return "", err
	}
	return id, nil
}

func (ur userRepository) Update(ctx context.Context, user users.User) error {
	q := `UPDATE users SET email = :email, password = :password, metadata = :metadata WHERE id = :id;`

	dbu, err := toDBUser(user)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	if _, err := ur.db.NamedExecContext(ctx, q, dbu); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (ur userRepository) UpdateUserMetadata(ctx context.Context, user users.User) error {
	var idq string
	if user.ID != "" {
		idq = "id = :id,"
	}

	q := fmt.Sprintf(`UPDATE users SET %s metadata = :metadata WHERE email = :email AND status = 'enabled'`, idq)

	dbu, err := toDBUser(user)
	if err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	if _, err := ur.db.NamedExecContext(ctx, q, dbu); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (ur userRepository) RetrieveByEmail(ctx context.Context, email string) (users.User, error) {
	q := `SELECT id, password, metadata FROM users WHERE email = $1 AND status = 'enabled'`

	dbu := dbUser{
		Email: email,
	}

	if err := ur.db.QueryRowxContext(ctx, q, email).StructScan(&dbu); err != nil {
		if err == sql.ErrNoRows {
			return users.User{}, errors.Wrap(dbutil.ErrNotFound, err)

		}
		return users.User{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return toUser(dbu)
}

func (ur userRepository) RetrieveByID(ctx context.Context, id string) (users.User, error) {
	q := `SELECT id, email, password, metadata, status FROM users WHERE id = $1`

	dbu := dbUser{
		ID: id,
	}

	if err := ur.db.QueryRowxContext(ctx, q, id).StructScan(&dbu); err != nil {
		if err == sql.ErrNoRows {
			return users.User{}, errors.Wrap(dbutil.ErrNotFound, err)

		}
		return users.User{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	return toUser(dbu)
}

func (ur userRepository) RetrieveByIDs(ctx context.Context, userIDs []string, pm users.PageMetadata) (users.UsersPage, error) {
	eq, ep, err := createEmailQuery("", pm.Email)
	if err != nil {
		return users.UsersPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	olq := dbutil.GetOffsetLimitQuery(pm.Limit)
	oq := dbutil.GetOrderQuery(pm.Order, domain.UserOrderFields)
	dq := dbutil.GetDirQuery(pm.Dir)

	mp, mq, err := dbutil.GetMetadataQuery(pm.Metadata)
	if err != nil {
		return users.UsersPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	aq := fmt.Sprintf("status = '%s'", pm.Status)
	if pm.Status == users.AllStatusKey {
		aq = ""
	}

	var query []string
	var emq string
	if eq != "" {
		query = append(query, eq)
	}
	if mq != "" {
		query = append(query, mq)
	}
	if aq != "" {
		query = append(query, aq)
	}

	if len(userIDs) > 0 {
		query = append(query, fmt.Sprintf("id IN ('%s')", strings.Join(userIDs, "','")))
	}
	if len(query) > 0 {
		emq = fmt.Sprintf(" WHERE %s", strings.Join(query, " AND "))
	}

	q := fmt.Sprintf(`SELECT id, email, metadata FROM users %s ORDER BY %s %s %s;`, emq, oq, dq, olq)

	params := map[string]any{
		"limit":    pm.Limit,
		"offset":   pm.Offset,
		"email":    ep,
		"metadata": mp,
	}

	rows, err := ur.db.NamedQueryContext(ctx, q, params)
	if err != nil {
		return users.UsersPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var items []users.User
	for rows.Next() {
		dbusr := dbUser{}
		if err := rows.StructScan(&dbusr); err != nil {
			return users.UsersPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		user, err := toUser(dbusr)
		if err != nil {
			return users.UsersPage{}, err
		}

		items = append(items, user)
	}

	cq := fmt.Sprintf(`SELECT COUNT(*) FROM users %s;`, emq)

	total, err := dbutil.Total(ctx, ur.db, cq, params)
	if err != nil {
		return users.UsersPage{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	page := users.UsersPage{
		Users: items,
		Total: total,
	}

	return page, nil
}

func (ur userRepository) BackupAll(ctx context.Context) ([]users.User, error) {
	q := `SELECT id, email, password, metadata, status FROM users;`

	rows, err := ur.db.NamedQueryContext(ctx, q, map[string]any{})
	if err != nil {
		return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}
	defer rows.Close()

	var items []users.User
	for rows.Next() {
		dbusr := dbUser{}
		if err := rows.StructScan(&dbusr); err != nil {
			return nil, errors.Wrap(dbutil.ErrRetrieveEntity, err)
		}

		user, err := toUser(dbusr)
		if err != nil {
			return nil, err
		}

		items = append(items, user)
	}

	return items, nil
}

func (ur userRepository) UpdatePassword(ctx context.Context, email, password string) error {
	q := `UPDATE users SET password = :password, failed_login_count = 0, failed_login_window_started_at = NULL WHERE status = 'enabled' AND email = :email`

	db := dbUser{
		Email: email,
		Password: sql.NullString{
			String: password,
			Valid:  password != "",
		},
	}

	if _, err := ur.db.NamedExecContext(ctx, q, db); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (ur userRepository) RegisterLoginAttempt(ctx context.Context, email string, maxAttempts int, window time.Duration, now time.Time) (users.User, error) {
	if maxAttempts < 1 {
		maxAttempts = users.DefLoginRateLimitEmailMax
	}
	if window <= 0 {
		window = users.DefLoginRateLimitWindow
	}
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	now = now.Truncate(time.Microsecond)
	windowMicros := window.Microseconds()
	if windowMicros < 1 {
		windowMicros = 1
	}

	q := `UPDATE users
		SET
			failed_login_count = CASE
				WHEN failed_login_window_started_at IS NULL
					OR failed_login_window_started_at + ($2::bigint * INTERVAL '1 microsecond') <= $3::timestamptz
				THEN 1
				WHEN failed_login_count <= $4::integer
				THEN failed_login_count + 1
				ELSE failed_login_count
			END,
			failed_login_window_started_at = CASE
				WHEN failed_login_window_started_at IS NULL
					OR failed_login_window_started_at + ($2::bigint * INTERVAL '1 microsecond') <= $3::timestamptz
				THEN $3::timestamptz
				ELSE failed_login_window_started_at
			END
		WHERE email = $1 AND status = 'enabled'
		RETURNING id, email, password, metadata, status, failed_login_count, failed_login_window_started_at`

	var (
		id              string
		retEmail        string
		password        sql.NullString
		metadataRaw     []byte
		status          string
		failedCount     int
		windowStartedAt sql.NullTime
	)

	err := ur.db.QueryRowxContext(ctx, q, email, windowMicros, now, maxAttempts).Scan(
		&id,
		&retEmail,
		&password,
		&metadataRaw,
		&status,
		&failedCount,
		&windowStartedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return users.User{}, errors.Wrap(dbutil.ErrNotFound, err)
		}
		return users.User{}, errors.Wrap(dbutil.ErrRetrieveEntity, err)
	}

	if failedCount > maxAttempts {
		retryAfter := window
		if windowStartedAt.Valid {
			retryAfter = windowStartedAt.Time.UTC().Add(window).Sub(now)
		}
		if retryAfter <= 0 {
			retryAfter = time.Millisecond
		}
		return users.User{}, &users.RateLimitError{RetryAfter: retryAfter}
	}

	metadata := users.Metadata{}
	if len(metadataRaw) > 0 {
		if err := json.Unmarshal(metadataRaw, &metadata); err != nil {
			return users.User{}, errors.Wrap(dbutil.ErrScanMetadata, err)
		}
	}

	return users.User{
		ID:       id,
		Email:    retEmail,
		Password: password.String,
		Metadata: metadata,
		Status:   status,
	}, nil
}

func (ur userRepository) ClearFailedLogins(ctx context.Context, email string) error {
	q := `UPDATE users SET failed_login_count = 0, failed_login_window_started_at = NULL WHERE status = 'enabled' AND email = :email`

	if _, err := ur.db.NamedExecContext(ctx, q, dbUser{Email: email}); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

func (ur userRepository) ChangeStatus(ctx context.Context, id, status string) error {
	q := fmt.Sprintf(`UPDATE users SET status = '%s' WHERE id = :id`, status)

	dbu := dbUser{
		ID: id,
	}

	if _, err := ur.db.NamedExecContext(ctx, q, dbu); err != nil {
		return errors.Wrap(dbutil.ErrUpdateEntity, err)
	}

	return nil
}

type dbUser struct {
	ID       string         `db:"id"`
	Email    string         `db:"email"`
	Password sql.NullString `db:"password"`
	Metadata []byte         `db:"metadata"`
	Status   string         `db:"status"`
}

func toDBUser(u users.User) (dbUser, error) {
	data := []byte("{}")
	if len(u.Metadata) > 0 {
		b, err := json.Marshal(u.Metadata)
		if err != nil {
			return dbUser{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
		data = b
	}

	return dbUser{
		ID:       u.ID,
		Email:    u.Email,
		Password: sql.NullString{String: u.Password, Valid: u.Password != ""},
		Metadata: data,
		Status:   u.Status,
	}, nil
}

func toUser(dbu dbUser) (users.User, error) {
	var metadata map[string]any
	if dbu.Metadata != nil {
		if err := json.Unmarshal([]byte(dbu.Metadata), &metadata); err != nil {
			return users.User{}, errors.Wrap(dbutil.ErrMalformedEntity, err)
		}
	}

	return users.User{
		ID:       dbu.ID,
		Email:    dbu.Email,
		Password: dbu.Password.String,
		Metadata: metadata,
		Status:   dbu.Status,
	}, nil
}

func createEmailQuery(entity string, email string) (string, string, error) {
	if email == "" {
		return "", "", nil
	}

	// Create LIKE operator to search Users with email containing a given string
	param := fmt.Sprintf(`%%%s%%`, email)
	query := fmt.Sprintf("%semail LIKE :email", entity)

	return query, param, nil
}
