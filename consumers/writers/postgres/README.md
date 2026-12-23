# Consumers - Writers - DB Schema

```sql
CREATE TABLE json (
    created   BIGINT,
    subtopic  VARCHAR(254),
    thing_id  VARCHAR(254),
    protocol  TEXT,
    payload   JSONB,
    lat       DOUBLE PRECISION,
    lon       DOUBLE PRECISION
);

CREATE TABLE senml (
    subtopic     VARCHAR(254) NOT NULL,
    thing_id     UUID NOT NULL,
    protocol     TEXT,
    name         TEXT NOT NULL,
    unit         TEXT,
    value        DOUBLE PRECISION,
    string_value TEXT,
    bool_value   BOOLEAN,
    data_value   BYTEA,
    sum          DOUBLE PRECISION,
    time         DOUBLE PRECISION NOT NULL,
    update_time  DOUBLE PRECISION,
    lat          DOUBLE PRECISION,
    lon          DOUBLE PRECISION
);
```

# Postgres writer

Postgres writer provides message repository implementation for Postgres.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                              | Description                               | Default               |
|---------------------------------------|-------------------------------------------|-----------------------|
| `MF_BROKER_URL`                       | Message broker instance URL               | nats://localhost:4222 |
| `MF_NATS_JETSTREAM_MAX_AGE`           | Max age of JetStream stream messages      | 168h                  |
| `MF_NATS_JETSTREAM_MAX_BYTES`         | Max size of the JetStream stream in bytes | 8589934592            |
| `MF_POSTGRES_WRITER_LOG_LEVEL`        | Service log level                         | error                 |
| `MF_POSTGRES_WRITER_PORT`             | Service HTTP port                         | 9104                  |
| `MF_POSTGRES_WRITER_METRICS_PORT`     | Metrics HTTP port                                              | 9308                  |
| `MF_POSTGRES_WRITER_DB_HOST`          | Postgres DB host                          | postgres              |
| `MF_POSTGRES_WRITER_DB_PORT`          | Postgres DB port                          | 5432                  |
| `MF_POSTGRES_WRITER_DB_USER`          | Postgres user                             | mainflux              |
| `MF_POSTGRES_WRITER_DB_PASS`          | Postgres password                         | mainflux              |
| `MF_POSTGRES_WRITER_DB`               | Postgres database name                    | mainflux              |
| `MF_POSTGRES_WRITER_DB_SSL_MODE`      | Postgres SSL mode                         | disabled              |
| `MF_POSTGRES_WRITER_DB_SSL_CERT`      | Postgres SSL certificate path             | ""                    |
| `MF_POSTGRES_WRITER_DB_SSL_KEY`       | Postgres SSL key                          | ""                    |
| `MF_POSTGRES_WRITER_DB_SSL_ROOT_CERT` | Postgres SSL root certificate path        | ""                    |

## Deployment

The service itself is distributed as Docker container. Check the [`postgres-writer`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/addons/postgres-writer/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the postgres writer
make postgres-writer

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_POSTGRES_WRITER_LOG_LEVEL=[Service log level] \
MF_POSTGRES_WRITER_PORT=[Service HTTP port] \
MF_POSTGRES_WRITER_METRICS_PORT=[Metrics HTTP port] \
MF_POSTGRES_WRITER_DB_HOST=[Postgres host] \
MF_POSTGRES_WRITER_DB_PORT=[Postgres port] \
MF_POSTGRES_WRITER_DB_USER=[Postgres user] \
MF_POSTGRES_WRITER_DB_PASS=[Postgres password] \
MF_POSTGRES_WRITER_DB=[Postgres database name] \
MF_POSTGRES_WRITER_DB_SSL_MODE=[Postgres SSL mode] \
MF_POSTGRES_WRITER_DB_SSL_CERT=[Postgres SSL cert] \
MF_POSTGRES_WRITER_DB_SSL_KEY=[Postgres SSL key] \
MF_POSTGRES_WRITER_DB_SSL_ROOT_CERT=[Postgres SSL Root cert] \
$GOBIN/mainfluxlabs-postgres-writer
```

## Usage

Starting service will start consuming normalized messages in SenML format.
