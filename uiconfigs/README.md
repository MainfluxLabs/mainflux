# UI Configs Service

The UI Configs service persists and manages UI configuration settings scoped per organization, per group, and per thing. Configuration payloads are arbitrary JSON objects — the service imposes no schema on the values stored, giving the frontend full flexibility over what it persists. The service also supports full **backup and restore** of all configs.

## Org Config

An org config stores frontend settings at the organization level (e.g. theme, language, dashboard layout).

| Field    | Description                                                    |
|----------|----------------------------------------------------------------|
| `org_id` | ID of the organization the config belongs to                   |
| `config` | Arbitrary JSON object containing the UI configuration settings |

## Group Config

A group config stores frontend settings at the group level.

| Field      | Description                                                    |
|------------|--------------------------------------------------------------|
| `group_id` | ID of the group the config belongs to                         |
| `config`   | Arbitrary JSON object containing the UI configuration settings |

## Thing Config

A thing config stores frontend settings for a specific thing (e.g. chart type, display unit, decimal precision).

| Field      | Description                                                    |
|------------|----------------------------------------------------------------|
| `thing_id` | ID of the thing the config belongs to                          |
| `group_id` | ID of the group the thing belongs to                           |
| `config`   | Arbitrary JSON object containing the UI configuration settings |

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                         | Description                                                                | Default                  |
|----------------------------------|----------------------------------------------------------------------------|--------------------------|
| `MF_UI_CONFIGS_LOG_LEVEL`        | Log level for the UI Configs service (debug, info, warn, error)            | error                    |
| `MF_UI_CONFIGS_HTTP_PORT`        | UI Configs service HTTP port                                               | 9029                     |
| `MF_UI_CONFIGS_METRICS_PORT`     | Metrics HTTP port, reachable only inside the deployment network            | 9324                     |
| `MF_JAEGER_URL`                  | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                          |
| `MF_UI_CONFIGS_DB_HOST`          | Database host address                                                      | localhost                |
| `MF_UI_CONFIGS_DB_PORT`          | Database host port                                                         | 5432                     |
| `MF_UI_CONFIGS_DB_USER`          | Database user                                                              | mainflux                 |
| `MF_UI_CONFIGS_DB_PASS`          | Database password                                                          | mainflux                 |
| `MF_UI_CONFIGS_DB`               | Name of the database used by the service                                   | uiconfigs                |
| `MF_UI_CONFIGS_DB_SSL_MODE`      | Database connection SSL mode (disable, require, verify-ca, verify-full)    | disable                  |
| `MF_UI_CONFIGS_DB_SSL_CERT`      | Path to the PEM encoded certificate file                                   |                          |
| `MF_UI_CONFIGS_DB_SSL_KEY`       | Path to the PEM encoded key file                                           |                          |
| `MF_UI_CONFIGS_DB_SSL_ROOT_CERT` | Path to the PEM encoded root certificate file                              |                          |
| `MF_UI_CONFIGS_CLIENT_TLS`       | Flag that indicates if TLS should be turned on                             | false                    |
| `MF_UI_CONFIGS_CA_CERTS`         | Path to trusted CAs in PEM format                                          |                          |
| `MF_UI_CONFIGS_SERVER_CERT`      | Path to server certificate in PEM format                                   |                          |
| `MF_UI_CONFIGS_SERVER_KEY`       | Path to server key in PEM format                                           |                          |
| `MF_THINGS_GRPC_URL`             | Things service gRPC URL                                                    | localhost:8183           |
| `MF_THINGS_GRPC_TIMEOUT`         | Things service gRPC request timeout                                        | 1s                       |
| `MF_AUTH_GRPC_URL`               | Auth service gRPC URL                                                      | localhost:8181           |
| `MF_AUTH_GRPC_TIMEOUT`           | Auth service gRPC request timeout in seconds                               | 1s                       |
| `MF_UI_CONFIGS_ES_URL`           | Event store URL                                                            | redis://localhost:6379/0 |
| `MF_UI_CONFIGS_EVENT_CONSUMER`   | Event store consumer name                                                  | uiconfigs                |

## Deployment

The service itself is distributed as Docker container. Check the [`uiconfigs`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the uiconfigs service
make uiconfigs

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_UI_CONFIGS_LOG_LEVEL=[UI Configs log level] \
MF_UI_CONFIGS_HTTP_PORT=[UI Configs service HTTP port] \
MF_UI_CONFIGS_METRICS_PORT=[Metrics HTTP port] \
MF_UI_CONFIGS_DB_HOST=[Database host address] \
MF_UI_CONFIGS_DB_PORT=[Database host port] \
MF_UI_CONFIGS_DB_USER=[Database user] \
MF_UI_CONFIGS_DB_PASS=[Database password] \
MF_UI_CONFIGS_DB=[UI Configs database name] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_THINGS_GRPC_TIMEOUT=[Things service gRPC request timeout] \
MF_AUTH_GRPC_URL=[Auth service gRPC URL] \
MF_AUTH_GRPC_TIMEOUT=[Auth service gRPC request timeout] \
$GOBIN/mainfluxlabs-uiconfigs
```

## Usage

For the full HTTP API reference, see the [OpenAPI specification](https://mainfluxlabs.github.io/docs/swagger/).
