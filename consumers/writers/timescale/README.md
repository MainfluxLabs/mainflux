# Timescale writer

Timescale writer provides message repository implementation for Timescale.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                               | Description                               | Default               |
|----------------------------------------|-------------------------------------------|-----------------------|
| `MF_BROKER_URL`                        | Message broker instance URL               | nats://localhost:4222 |
| `MF_NATS_JETSTREAM_MAX_AGE`            | Max age of JetStream stream messages      | 168h                  |
| `MF_NATS_JETSTREAM_MAX_BYTES`          | Max size of the JetStream stream in bytes | 8589934592            |
| `MF_TIMESCALE_WRITER_LOG_LEVEL`        | Service log level                         | error                 |
| `MF_TIMESCALE_WRITER_PORT`             | Service HTTP port                         | 9104                  |
| `MF_TIMESCALE_WRITER_METRICS_PORT`     | Metrics HTTP port                                              | 9309                  |
| `MF_TIMESCALE_WRITER_DB_HOST`          | Timescale DB host                         | timescale-db          |
| `MF_TIMESCALE_WRITER_DB_PORT`          | Timescale DB port                         | 5432                  |
| `MF_TIMESCALE_WRITER_DB_USER`          | Timescale user                            | mainflux              |
| `MF_TIMESCALE_WRITER_DB_PASS`          | Timescale password                        | mainflux              |
| `MF_TIMESCALE_WRITER_DB`               | Timescale database name                   | mainflux              |
| `MF_TIMESCALE_WRITER_DB_SSL_MODE`      | Timescale SSL mode                        | disabled              |
| `MF_TIMESCALE_WRITER_DB_SSL_CERT`      | Timescale SSL certificate path            | ""                    |
| `MF_TIMESCALE_WRITER_DB_SSL_KEY`       | Timescale SSL key                         | ""                    |
| `MF_TIMESCALE_WRITER_DB_SSL_ROOT_CERT` | Timescale SSL root certificate path       | ""                    |

## Deployment

The service itself is distributed as Docker container. Check the [`timescale-writer`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/addons/timescale-writer/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the timescale writer
make timescale-writer

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_TIMESCALE_WRITER_LOG_LEVEL=[Service log level] \
MF_TIMESCALE_WRITER_PORT=[Service HTTP port] \
MF_TIMESCALE_WRITER_METRICS_PORT=[Metrics HTTP port] \
MF_TIMESCALE_WRITER_DB_HOST=[Timescale host] \
MF_TIMESCALE_WRITER_DB_PORT=[Timescale port] \
MF_TIMESCALE_WRITER_DB_USER=[Timescale user] \
MF_TIMESCALE_WRITER_DB_PASS=[Timescale password] \
MF_TIMESCALE_WRITER_DB=[Timescale database name] \
MF_TIMESCALE_WRITER_DB_SSL_MODE=[Timescale SSL mode] \
MF_TIMESCALE_WRITER_DB_SSL_CERT=[Timescale SSL cert] \
MF_TIMESCALE_WRITER_DB_SSL_KEY=[Timescale SSL key] \
MF_TIMESCALE_WRITER_DB_SSL_ROOT_CERT=[Timescale SSL Root cert] \
$GOBIN/mainfluxlabs-timescale-writer
```

## Usage

Starting service will start consuming normalized messages in SenML format.
