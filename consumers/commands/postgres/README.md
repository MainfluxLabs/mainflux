# Commands - DB Schema

```sql
CREATE TABLE IF NOT EXISTS commands (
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
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_commands_recipient_created
    ON commands (recipient_type, recipient_id, created, subtopic, payload_hash);
```

`created` is a Unix timestamp in nanoseconds. `sender_id` is `NULL` for commands sent by a platform
service.
