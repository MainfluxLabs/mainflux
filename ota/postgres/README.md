# OTA - DB Schema

```sql
CREATE TABLE IF NOT EXISTS updates (
    id                UUID PRIMARY KEY,
    group_id          UUID NOT NULL,
    file_name         VARCHAR(255) NOT NULL,
    version           VARCHAR(254) NOT NULL,
    file_size         BIGINT NOT NULL DEFAULT 0,
    checksum          VARCHAR(64) NOT NULL DEFAULT '',
    description       TEXT NOT NULL DEFAULT '',
    timeout           BIGINT NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL,
    start_at          TIMESTAMPTZ,
    started_at        TIMESTAMPTZ,
    targets           BIGINT NOT NULL DEFAULT 0,
    scheduled_count   BIGINT NOT NULL DEFAULT 0,
    pending_count     BIGINT NOT NULL DEFAULT 0,
    downloading_count BIGINT NOT NULL DEFAULT 0,
    installing_count  BIGINT NOT NULL DEFAULT 0,
    succeeded_count   BIGINT NOT NULL DEFAULT 0,
    failed_count      BIGINT NOT NULL DEFAULT 0,
    status            VARCHAR(32) NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_updates_group_id_status ON updates (group_id, status);
CREATE INDEX IF NOT EXISTS idx_updates_scheduled_start_at ON updates (start_at)
    WHERE status = 'scheduled';

CREATE TABLE IF NOT EXISTS thing_updates (
    update_id        UUID NOT NULL REFERENCES updates (id) ON DELETE CASCADE,
    thing_id         UUID NOT NULL,
    status           VARCHAR(16) NOT NULL,
    error            VARCHAR(255) NOT NULL DEFAULT '',
    reported_version VARCHAR(254) NOT NULL DEFAULT '',
    updated_at       TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (update_id, thing_id)
);

CREATE INDEX IF NOT EXISTS idx_thing_updates_thing_id_status ON thing_updates (thing_id, status);
CREATE INDEX IF NOT EXISTS idx_thing_updates_status_updated_at ON thing_updates (status, updated_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_thing_updates_one_active ON thing_updates (thing_id)
    WHERE status IN ('pending', 'downloading', 'installing');
```

`timeout` is stored in seconds. `start_at` is `NULL` for updates that start when created, and
`started_at` is `NULL` until the update starts.
