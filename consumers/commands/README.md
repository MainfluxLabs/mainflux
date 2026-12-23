# Commands Service

The commands service stores every command published to a thing or a group, so users can see what
was sent, to which thing or group, and by whom. It consumes the thing and group command subjects
from the message broker and serves the stored commands over HTTP.

## Commands

| Field              | Description                                                                              |
| ------------------ | ---------------------------------------------------------------------------------------- |
| `id`               | Command ID (UUID), assigned when the command is stored                                   |
| `sender_type`      | `user`, `thing` or `system` (a platform service) - who sent the command                  |
| `sender_id`        | ID of the sending user or thing; empty for `system` commands                             |
| `subtopic`         | Command subtopic                                                                         |
| `protocol`         | Protocol or service the command was sent with (`http`, `mqtt`, `certs`, `shadows`…)      |
| `payload`          | Command payload, stored as sent; not stored for commands sent by the certs service       |
| `payload_encoding` | How `payload` is returned over HTTP: `json`, `text` or `base64`; empty without a payload |
| `created`          | Unix time in nanoseconds when the command was sent                                       |
| `status`           | `sent`                                                                                   |

A command sent to a group is stored once, with the group as its recipient, not once per thing of the
group. OTA updates use their own subjects and are tracked by the OTA service.

List the commands sent to a thing with `GET /things/{id}/commands` and the ones sent to a group with
`GET /groups/{id}/commands`. Both require viewer access to the thing or group and can be filtered by
`protocol`, `subtopic`, `sender_type`, `sender_id` and a `from`/`to` time range in nanoseconds.

Delete the commands sent to a thing with `DELETE /things/{id}/commands` and the ones sent to a group
with `DELETE /groups/{id}/commands`. Both require admin access to the thing or group; without filters
they delete all of its commands, and the same filters as listing limit what is deleted.

The service also subscribes to the things event stream. When a thing is removed, the commands sent to
it are deleted; when a group is removed, the commands sent to the group and to its things are deleted.
Commands a removed thing sent to other things are kept.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                       | Description                                                                | Default                  |
| ------------------------------ | -------------------------------------------------------------------------- | ------------------------ |
| `MF_COMMANDS_LOG_LEVEL`        | Log level for the commands service (debug, info, warn, error)              | error                    |
| `MF_BROKER_URL`                | Message broker instance URL                                                | nats://localhost:4222    |
| `MF_NATS_JETSTREAM_MAX_AGE`    | Max age of JetStream stream messages                                       | 168h                     |
| `MF_NATS_JETSTREAM_MAX_BYTES`  | Max size of the JetStream stream in bytes                                  | 8589934592               |
| `MF_COMMANDS_HTTP_PORT`        | Commands service HTTP port                                                 | 9034                     |
| `MF_COMMANDS_METRICS_PORT`     | Metrics HTTP port, reachable only inside the deployment network            | 9320                     |
| `MF_JAEGER_URL`                | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                          |
| `MF_COMMANDS_DB_HOST`          | Database host address                                                      | localhost                |
| `MF_COMMANDS_DB_PORT`          | Database host port                                                         | 5432                     |
| `MF_COMMANDS_DB_USER`          | Database user                                                              | mainflux                 |
| `MF_COMMANDS_DB_PASS`          | Database password                                                          | mainflux                 |
| `MF_COMMANDS_DB`               | Name of the database used by the service                                   | commands                 |
| `MF_COMMANDS_DB_SSL_MODE`      | Database connection SSL mode (disable, require, verify-ca, verify-full)    | disable                  |
| `MF_COMMANDS_DB_SSL_CERT`      | Path to the PEM encoded certificate file                                   |                          |
| `MF_COMMANDS_DB_SSL_KEY`       | Path to the PEM encoded key file                                           |                          |
| `MF_COMMANDS_DB_SSL_ROOT_CERT` | Path to the PEM encoded root certificate file                              |                          |
| `MF_COMMANDS_CLIENT_TLS`       | Flag that indicates if TLS should be turned on                             | false                    |
| `MF_COMMANDS_CA_CERTS`         | Path to trusted CAs in PEM format                                          |                          |
| `MF_COMMANDS_SERVER_CERT`      | Path to server certificate in PEM format                                   |                          |
| `MF_COMMANDS_SERVER_KEY`       | Path to server key in PEM format                                           |                          |
| `MF_THINGS_GRPC_URL`           | Things service gRPC URL                                                    | localhost:8183           |
| `MF_THINGS_GRPC_TIMEOUT`       | Things service gRPC request timeout                                        | 1s                       |
| `MF_AUTH_GRPC_URL`             | Auth service gRPC URL                                                      | localhost:8181           |
| `MF_AUTH_GRPC_TIMEOUT`         | Auth service gRPC request timeout in seconds                               | 1s                       |
| `MF_COMMANDS_ES_URL`           | Event store URL                                                            | redis://localhost:6379/0 |

## Deployment

The service itself is distributed as Docker container. Check the [`commands`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the commands service
make commands

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_COMMANDS_LOG_LEVEL=[Commands log level] \
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_COMMANDS_HTTP_PORT=[Commands service HTTP port] \
MF_COMMANDS_METRICS_PORT=[Metrics HTTP port] \
MF_COMMANDS_DB_HOST=[Database host address] \
MF_COMMANDS_DB_PORT=[Database host port] \
MF_COMMANDS_DB_USER=[Database user] \
MF_COMMANDS_DB_PASS=[Database password] \
MF_COMMANDS_DB=[Commands database name] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_THINGS_GRPC_TIMEOUT=[Things service gRPC request timeout] \
MF_AUTH_GRPC_URL=[Auth service gRPC URL] \
MF_AUTH_GRPC_TIMEOUT=[Auth service gRPC request timeout] \
MF_COMMANDS_ES_URL=[Event store URL] \
$GOBIN/mainfluxlabs-commands
```

## Usage

For the full HTTP API reference, see the [OpenAPI specification](https://mainfluxlabs.github.io/docs/swagger/).
