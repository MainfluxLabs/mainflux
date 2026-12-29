# Alarms

Alarms service consumes messages published by the Rules engine or Lua scripts and persists triggered alarms to a PostgreSQL database. Each alarm records which thing triggered it, which rule or script caused it, the message subtopic and protocol, severity level, and lifecycle status.

## Data Model

| Field       | Type            | Description                                                                                       |
| ----------- | --------------- | ------------------------------------------------------------------------------------------------- |
| `id`        | UUID            | Unique alarm identifier                                                                           |
| `thing_id`  | UUID            | ID of the thing that triggered the alarm                                                          |
| `group_id`  | UUID            | ID of the group the thing belongs to                                                              |
| `rule_id`   | UUID (optional) | ID of the rule that triggered the alarm (mutually exclusive with `script_id`)                     |
| `script_id` | UUID (optional) | ID of the Lua script that triggered the alarm (mutually exclusive with `rule_id`)                 |
| `subtopic`  | string          | Message subtopic                                                                                  |
| `protocol`  | string          | Protocol used to publish the triggering message                                                   |
| `rule`      | JSON (optional) | Conditions and operator of the rule that triggered the alarm. Only present for rule-based alarms. |
| `level`     | integer         | Alarm severity: 1=info, 2=low, 3=medium, 4=high, 5=critical                                       |
| `status`    | string          | Alarm lifecycle status: `active` (default, set on creation), `noted`, or `cleared`                |
| `created`   | int64           | Unix timestamp (nanoseconds) when the alarm was created                                           |

## Alarm stats

`GET /groups/{groupId}/alarms/stats` and `GET /orgs/{orgId}/alarms/stats` return the number of alarms per level and status from one grouped query. Combinations without alarms are left out. The organization endpoint counts the alarms of the organization groups the user can view.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                      | Description                                                                | Default                  |
| ----------------------------- | -------------------------------------------------------------------------- | ------------------------ |
| `MF_ALARMS_LOG_LEVEL`         | Log level for the Alarms service (debug, info, warn, error)                | error                    |
| `MF_BROKER_URL`               | Message broker instance URL                                                | nats://localhost:4222    |
| `MF_NATS_JETSTREAM_MAX_AGE`   | Max age of JetStream stream messages                                       | 168h                     |
| `MF_NATS_JETSTREAM_MAX_BYTES` | Max size of the JetStream stream in bytes                                  | 8589934592               |
| `MF_ALARMS_HTTP_PORT`         | Alarms service HTTP port                                                   | 9026                     |
| `MF_ALARMS_METRICS_PORT`      | Metrics HTTP port                                                          | 9321                     |
| `MF_JAEGER_URL`               | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                          |
| `MF_ALARMS_DB_HOST`           | Database host address                                                      | localhost                |
| `MF_ALARMS_DB_PORT`           | Database host port                                                         | 5432                     |
| `MF_ALARMS_DB_USER`           | Database user                                                              | mainflux                 |
| `MF_ALARMS_DB_PASS`           | Database password                                                          | mainflux                 |
| `MF_ALARMS_DB`                | Name of the database used by the service                                   | alarms                   |
| `MF_ALARMS_DB_SSL_MODE`       | Database connection SSL mode (disable, require, verify-ca, verify-full)    | disable                  |
| `MF_ALARMS_DB_SSL_CERT`       | Path to the PEM encoded certificate file                                   |                          |
| `MF_ALARMS_DB_SSL_KEY`        | Path to the PEM encoded key file                                           |                          |
| `MF_ALARMS_DB_SSL_ROOT_CERT`  | Path to the PEM encoded root certificate file                              |                          |
| `MF_ALARMS_CLIENT_TLS`        | Flag that indicates if TLS should be turned on                             | false                    |
| `MF_ALARMS_CA_CERTS`          | Path to trusted CAs in PEM format                                          |                          |
| `MF_ALARMS_SERVER_CERT`       | Path to server certificate in PEM format                                   |                          |
| `MF_ALARMS_SERVER_KEY`        | Path to server key in PEM format                                           |                          |
| `MF_THINGS_GRPC_URL`          | Things service gRPC URL                                                    | localhost:8183           |
| `MF_THINGS_GRPC_TIMEOUT`      | Things service gRPC request timeout                                        | 1s                       |
| `MF_ALARMS_ES_URL`            | Event store URL                                                            | redis://localhost:6379/0 |
| `MF_ALARMS_ES_STREAM_MAXLEN`  | Approximate maximum number of entries kept in the event stream             | 100000                   |
| `MF_ALARMS_ES_BUFFER_SIZE`    | Capacity of the in-memory buffer for events awaiting publishing            | 10000                    |

## Deployment

The service itself is distributed as Docker container. Check the [`alarms`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the alarms service
make alarms

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_ALARMS_LOG_LEVEL=[Alarms log level] \
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_ALARMS_HTTP_PORT=[Alarms service HTTP port] \
MF_ALARMS_METRICS_PORT=[Metrics HTTP port] \
MF_ALARMS_DB_HOST=[Database host address] \
MF_ALARMS_DB_PORT=[Database host port] \
MF_ALARMS_DB_USER=[Database user] \
MF_ALARMS_DB_PASS=[Database password] \
MF_ALARMS_DB=[Alarms database name] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_THINGS_GRPC_TIMEOUT=[Things service gRPC request timeout] \
$GOBIN/mainfluxlabs-alarms
```

## Usage

Starting the service will begin consuming alarm messages from the message broker and persisting them to the database. For more information about service capabilities and its usage, please check out the [API documentation](https://mainfluxlabs.github.io/docs/swagger/).
