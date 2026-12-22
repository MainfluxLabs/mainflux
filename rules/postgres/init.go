package postgres

import (
	"fmt"

	"github.com/MainfluxLabs/mainflux/pkg/dbutil"
	_ "github.com/jackc/pgx/v5/stdlib" // required for SQL access
	"github.com/jmoiron/sqlx"

	migrate "github.com/rubenv/sql-migrate"
)

// Config defines the options that are used when connecting to a PostgreSQL instance.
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
// unapplied database migrations. A non-nil error is returned to indicate failure.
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
				Id: "rules_01",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS rules (
						id          UUID PRIMARY KEY,
						profile_id  UUID NOT NULL,
						group_id    UUID NOT NULL, 
						name        VARCHAR(254) NOT NULL,
						description VARCHAR(1024),
						condition   JSONB NOT NULL,
						actions     JSONB NOT NULL
					)`,
				},
				Down: []string{"DROP TABLE rules"},
			},
			{
				Id: "rules_02",
				Up: []string{
					`ALTER TABLE rules RENAME COLUMN condition TO conditions`,
					`ALTER TABLE rules ADD COLUMN operator VARCHAR(3) NOT NULL DEFAULT ''`,
					`UPDATE rules
					 SET conditions = jsonb_build_array(jsonb_set(conditions, '{comparator}', conditions->'operator') - 'operator')
					 WHERE jsonb_typeof(conditions) = 'object'`,
				},
			},
			{
				Id: "rules_03",
				Up: []string{
					`ALTER TABLE rules DROP COLUMN IF EXISTS profile_id;`,
				},
			},
			{
				Id: "rules_04",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS rules_things (
						rule_id   UUID NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
						thing_id  UUID NOT NULL,
						PRIMARY KEY (rule_id, thing_id)
					);`,
				},
			},
			{
				Id: "rules_05",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS lua_scripts (
						id          UUID NOT NULL,
						group_id    UUID NOT NULL,
						script      VARCHAR(65535) NOT NULL,
						name        VARCHAR NOT NULL,
						description VARCHAR NOT NULL,
						PRIMARY KEY (id)
					);`,
					`CREATE TABLE IF NOT EXISTS lua_scripts_things (
						thing_id      UUID NOT NULL,
						lua_script_id UUID NOT NULL,
						PRIMARY KEY (thing_id, lua_script_id),
						FOREIGN KEY (lua_script_id) REFERENCES lua_scripts (id) ON DELETE CASCADE
					);`,
					`CREATE TABLE IF NOT EXISTS lua_script_runs (
						id          UUID NOT NULL,
						script_id   UUID NOT NULL,
						thing_id    UUID NOT NULL,
						logs        JSONB NOT NULL,
						started_at  TIMESTAMPTZ NOT NULL,
						finished_at TIMESTAMPTZ NOT NULL,
						status      TEXT NOT NULL,
						error       TEXT NULL,
						PRIMARY KEY (id),
						FOREIGN KEY (script_id) REFERENCES lua_scripts (id) ON DELETE CASCADE
					);`,
					`CREATE INDEX IF NOT EXISTS idx_lua_script_runs_thing_id ON lua_script_runs(thing_id)`,
					`CREATE INDEX IF NOT EXISTS idx_lua_script_runs_script_id ON lua_script_runs(script_id)`,
				},
				Down: []string{
					`DROP TABLE IF EXISTS lua_scripts;`,
					`DROP TABLE IF EXISTS lua_scripts_things;`,
					`DROP TABLE IF EXISTS lua_script_runs;`,
					`DROP INDEX IF EXISTS idx_lua_script_runs_thing_id;`,
					`DROP INDEX IF EXISTS idx_lua_script_runs_script_id;`,
				},
			},
			{
				Id: "rules_06",
				Up: []string{
					`ALTER TABLE rules ADD COLUMN IF NOT EXISTS input_type TEXT NOT NULL DEFAULT 'message'`,
					`CREATE INDEX IF NOT EXISTS idx_rules_group_input_type ON rules (group_id, input_type)`,
					`CREATE INDEX IF NOT EXISTS idx_rules_things_thing_id ON rules_things (thing_id)`,
				},
				Down: []string{
					`DROP INDEX IF EXISTS idx_rules_things_thing_id`,
					`DROP INDEX IF EXISTS idx_rules_group_input_type`,
					`ALTER TABLE rules DROP COLUMN IF EXISTS input_type`,
				},
			},
			{
				Id: "rules_07",
				Up: []string{
					`ALTER TABLE rules ADD COLUMN IF NOT EXISTS input_config JSONB NOT NULL DEFAULT '{}'`,
				},
				Down: []string{
					`ALTER TABLE rules DROP COLUMN IF EXISTS input_config`,
				},
			},
			{
				Id: "rules_08",
				Up: []string{
					`DROP TABLE IF EXISTS lua_scripts_things`,
				},
				Down: []string{
					`CREATE TABLE IF NOT EXISTS lua_scripts_things (
						thing_id      UUID NOT NULL,
						lua_script_id UUID NOT NULL,
						PRIMARY KEY (thing_id, lua_script_id),
						FOREIGN KEY (lua_script_id) REFERENCES lua_scripts (id) ON DELETE CASCADE
					);`,
				},
			},
			{
				// Backfills the "type" field on conditions created before script conditions
				// existed, when every condition was implicitly a threshold condition.
				Id: "rules_09",
				Up: []string{
					`UPDATE rules
					 SET conditions = (
						 SELECT jsonb_agg(elem || jsonb_build_object('type', COALESCE(elem->>'type', 'threshold')))
						 FROM jsonb_array_elements(conditions) AS elem
					 )
					 WHERE EXISTS (
						 SELECT 1 FROM jsonb_array_elements(conditions) AS elem WHERE NOT (elem ? 'type')
					 )`,
				},
			},
			{
				Id: "rules_10",
				Up: []string{
					`ALTER TABLE lua_script_runs ADD COLUMN IF NOT EXISTS rule_id UUID NULL REFERENCES rules (id) ON DELETE CASCADE`,
					`CREATE INDEX IF NOT EXISTS idx_lua_script_runs_rule_id ON lua_script_runs(rule_id)`,
				},
				Down: []string{
					`DROP INDEX IF EXISTS idx_lua_script_runs_rule_id`,
					`ALTER TABLE lua_script_runs DROP COLUMN IF EXISTS rule_id`,
				},
			},
			{
				Id: "rules_11",
				Up: []string{
					`CREATE TABLE IF NOT EXISTS rule_runs (
						id          UUID NOT NULL,
						rule_id     UUID NOT NULL,
						thing_id    UUID NOT NULL,
						started_at  TIMESTAMPTZ NOT NULL,
						finished_at TIMESTAMPTZ NOT NULL,
						status      TEXT NOT NULL,
						details     JSON NOT NULL,
						PRIMARY KEY (id),
						FOREIGN KEY (rule_id) REFERENCES rules (id) ON DELETE CASCADE
					)`,
					`CREATE INDEX IF NOT EXISTS idx_rule_runs_rule_id ON rule_runs (rule_id)`,
				},
				Down: []string{
					`DROP INDEX IF EXISTS idx_rule_runs_rule_id`,
					`DROP TABLE IF EXISTS rule_runs`,
				},
			},
			{
				Id: "rules_12",
				Up: []string{
					`CREATE INDEX IF NOT EXISTS idx_rule_runs_thing_id ON rule_runs (thing_id)`,
				},
				Down: []string{
					`DROP INDEX IF EXISTS idx_rule_runs_thing_id`,
				},
			},
			{
				Id: "rules_13",
				Up: []string{
					`DROP TABLE IF EXISTS lua_script_runs`,
				},
				Down: []string{
					`CREATE TABLE IF NOT EXISTS lua_script_runs (
						id          UUID NOT NULL,
						script_id   UUID NOT NULL,
						rule_id     UUID NULL,
						thing_id    UUID NOT NULL,
						logs        JSONB NOT NULL,
						started_at  TIMESTAMPTZ NOT NULL,
						finished_at TIMESTAMPTZ NOT NULL,
						status      TEXT NOT NULL,
						error       TEXT NULL,
						PRIMARY KEY (id),
						FOREIGN KEY (script_id) REFERENCES lua_scripts (id) ON DELETE CASCADE,
						FOREIGN KEY (rule_id) REFERENCES rules (id) ON DELETE CASCADE
					)`,
					`CREATE INDEX IF NOT EXISTS idx_lua_script_runs_thing_id ON lua_script_runs (thing_id)`,
					`CREATE INDEX IF NOT EXISTS idx_lua_script_runs_script_id ON lua_script_runs (script_id)`,
					`CREATE INDEX IF NOT EXISTS idx_lua_script_runs_rule_id ON lua_script_runs (rule_id)`,
				},
			},
			{
				Id: "rules_14",
				Up: []string{
					`ALTER TABLE rules_things ADD COLUMN IF NOT EXISTS last_lat DOUBLE PRECISION`,
					`ALTER TABLE rules_things ADD COLUMN IF NOT EXISTS last_lon DOUBLE PRECISION`,
				},
				Down: []string{
					`ALTER TABLE rules_things DROP COLUMN IF EXISTS last_lon`,
					`ALTER TABLE rules_things DROP COLUMN IF EXISTS last_lat`,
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
