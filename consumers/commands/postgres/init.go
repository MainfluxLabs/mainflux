// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // required for SQL access
	"github.com/jmoiron/sqlx"

	migrate "github.com/rubenv/sql-migrate"
)

// Config defines the options that are used when connecting to a PostgreSQL instance
type Config struct {
	Host        string
	Port        string
	User        string
	Pass        string
	Name        string
	SSLMode     string
	SSLCert     string
	SSLKey      string
	SSLRootCert string
}

// Connect creates a connection to the PostgreSQL instance and applies any
// unapplied database migrations. A non-nil error is returned to indicate
// failure.
func Connect(cfg Config) (*sqlx.DB, error) {
	url := fmt.Sprintf(
		"host=%s port=%s user=%s dbname=%s password=%s sslmode=%s sslcert=%s sslkey=%s sslrootcert=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Name, cfg.Pass, cfg.SSLMode, cfg.SSLCert, cfg.SSLKey, cfg.SSLRootCert,
	)

	db, err := sqlx.Open("pgx", url)
	if err != nil {
		return nil, err
	}

	if err := migrateDB(db); err != nil {
		return nil, err
	}
	return db, nil
}

func migrateDB(db *sqlx.DB) error {
	migrations := &migrate.MemoryMigrationSource{
		Migrations: []*migrate.Migration{
			{
				Id: "commands_01",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS commands (
						id             UUID PRIMARY KEY,
						recipient_type VARCHAR(16) NOT NULL,
						recipient_id   UUID NOT NULL,
						sender_type    VARCHAR(16) NOT NULL,
						sender_id      UUID,
						subtopic       TEXT NOT NULL DEFAULT '',
						protocol       TEXT NOT NULL DEFAULT '',
						payload        BYTEA,
						payload_hash   INTEGER NOT NULL,
						created        BIGINT NOT NULL,
						status         VARCHAR(16) NOT NULL
					)`,
					`CREATE UNIQUE INDEX IF NOT EXISTS idx_commands_recipient_created
						ON commands (recipient_type, recipient_id, created, subtopic, payload_hash)`,
				},
				Down: []string{
					"DROP TABLE commands",
				},
			},
		},
	}
	_, err := migrate.Exec(db.DB, "postgres", migrations, migrate.Up)
	return err
}
