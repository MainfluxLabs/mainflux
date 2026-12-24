# Rules - DB Schema

```sql
CREATE TABLE IF NOT EXISTS rules (
    id          UUID PRIMARY KEY,
    group_id    UUID NOT NULL,
    name        VARCHAR(254) NOT NULL,
    description VARCHAR(1024),
    conditions  JSONB NOT NULL,
    operator    VARCHAR(3) NOT NULL,
    actions     JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS rules_things (
    rule_id   UUID NOT NULL REFERENCES rules(id) ON DELETE CASCADE,
    thing_id  UUID NOT NULL,
    last_lat  DOUBLE PRECISION,
    last_lon  DOUBLE PRECISION,
    PRIMARY KEY (rule_id, thing_id)
);

CREATE TABLE IF NOT EXISTS lua_scripts (
    id          UUID NOT NULL,
    group_id    UUID NOT NULL,
    script      VARCHAR(65535) NOT NULL,
    name        VARCHAR NOT NULL,
    description VARCHAR NOT NULL,
    PRIMARY KEY (id)
);

CREATE TABLE IF NOT EXISTS rule_runs (
    id          UUID NOT NULL,
    rule_id     UUID NOT NULL,
    thing_id    UUID NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL,
    status      TEXT NOT NULL,
    details     JSON NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (rule_id) REFERENCES rules (id) ON DELETE CASCADE
);
```
