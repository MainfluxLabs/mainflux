// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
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
	url := fmt.Sprintf("host=%s port=%s user=%s dbname=%s password=%s sslmode=%s sslcert=%s sslkey=%s sslrootcert=%s", cfg.Host, cfg.Port, cfg.User, cfg.Name, cfg.Pass, cfg.SSLMode, cfg.SSLCert, cfg.SSLKey, cfg.SSLRootCert)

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
				Id: "messages_01",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS messages (
						subtopic      VARCHAR(254),
						publisher     UUID,
						protocol      TEXT,
						name          TEXT,
						unit          TEXT,
						value         FLOAT,
						string_value  TEXT,
						bool_value    BOOL,
						data_value    BYTEA,
						sum           FLOAT,
						time          FLOAT,
						update_time   FLOAT,
						PRIMARY KEY   (time, publisher, subtopic, name)
					)`,
				},
				Down: []string{
					"DROP TABLE messages",
					"DROP TABLE json",
				},
			},
			{
				Id: "messages_02",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS json (
						created       BIGINT,
						subtopic      VARCHAR(254),
						publisher     VARCHAR(254),
						protocol      TEXT,
						payload       JSONB
					)`,
				},
				Down: []string{
					"DROP TABLE json",
				},
			},
			{
				Id: "messages_03",
				Up: []string{
					`ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_pkey`,
				},
			},
			{
				Id: "messages_04",
				Up: []string{
					`ALTER TABLE messages ALTER COLUMN time TYPE BIGINT USING CAST(time AS BIGINT);`,
				},
			},
			{
				Id: "messages_05",
				Up: []string{
					`ALTER TABLE messages RENAME TO senml;`,
				},
			},
			{
				Id: "messages_06",
				Up: []string{
					`CREATE INDEX IF NOT EXISTS idx_json_created ON json(created DESC)`,
					`CREATE INDEX IF NOT EXISTS idx_json_publisher_created ON json(publisher, created DESC)`,
					`CREATE INDEX IF NOT EXISTS idx_senml_publisher_time ON senml(publisher, time DESC)`,
				},
				Down: []string{
					"DROP INDEX IF EXISTS idx_json_created",
					"DROP INDEX IF EXISTS idx_json_publisher_created",
					"DROP INDEX IF EXISTS idx_senml_publisher_time",
				},
			},
			{
				Id: "messages_07",
				Up: []string{
					`ALTER TABLE json ADD COLUMN IF NOT EXISTS payload_hash INTEGER`,
					`CREATE UNIQUE INDEX IF NOT EXISTS idx_json_dedup ON json(created, publisher, subtopic, payload_hash)`,
				},
				Down: []string{
					"DROP INDEX IF EXISTS idx_json_dedup",
					"ALTER TABLE json DROP COLUMN IF EXISTS payload_hash",
				},
			},
			{
				Id: "messages_08",
				Up: []string{
					`ALTER TABLE json RENAME COLUMN publisher TO thing_id`,
					`ALTER TABLE senml RENAME COLUMN publisher TO thing_id`,
					`ALTER INDEX IF EXISTS idx_json_publisher_created RENAME TO idx_json_thing_id_created`,
					`ALTER INDEX IF EXISTS idx_senml_publisher_time RENAME TO idx_senml_thing_id_time`,
				},
				Down: []string{
					`ALTER INDEX IF EXISTS idx_senml_thing_id_time RENAME TO idx_senml_publisher_time`,
					`ALTER INDEX IF EXISTS idx_json_thing_id_created RENAME TO idx_json_publisher_created`,
					`ALTER TABLE senml RENAME COLUMN thing_id TO publisher`,
					`ALTER TABLE json RENAME COLUMN thing_id TO publisher`,
				},
			},
			{
				Id: "messages_09",
				Up: []string{
					`ALTER TABLE json ADD COLUMN IF NOT EXISTS lat DOUBLE PRECISION`,
					`ALTER TABLE json ADD COLUMN IF NOT EXISTS lon DOUBLE PRECISION`,
					`CREATE INDEX IF NOT EXISTS idx_json_thing_id_created_location
						ON json(thing_id, created DESC) INCLUDE (lat, lon) WHERE lat IS NOT NULL`,
					`ALTER TABLE senml ADD COLUMN IF NOT EXISTS lat DOUBLE PRECISION`,
					`ALTER TABLE senml ADD COLUMN IF NOT EXISTS lon DOUBLE PRECISION`,
					`CREATE INDEX IF NOT EXISTS idx_senml_thing_id_time_location
						ON senml(thing_id, time DESC) INCLUDE (lat, lon) WHERE lat IS NOT NULL`,
				},
				Down: []string{
					"DROP INDEX IF EXISTS idx_senml_thing_id_time_location",
					"ALTER TABLE senml DROP COLUMN IF EXISTS lon",
					"ALTER TABLE senml DROP COLUMN IF EXISTS lat",
					"DROP INDEX IF EXISTS idx_json_thing_id_created_location",
					"ALTER TABLE json DROP COLUMN IF EXISTS lon",
					"ALTER TABLE json DROP COLUMN IF EXISTS lat",
				},
			},
		},
	}

	if err := dbutil.PadMigrationIDs(db.DB, migrations.Migrations); err != nil {
		return err
	}

	_, err := migrate.Exec(db.DB, "postgres", migrations, migrate.Up)
	return err
}
