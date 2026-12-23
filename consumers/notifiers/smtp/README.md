# SMTP Notifier

SMTP Notifier implements notifier for send SMTP notifications and provides notifier management.

## Configuration

The Subscription service using SMTP Notifier is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                            | Description                                                                | Default                  |
|-------------------------------------|----------------------------------------------------------------------------|--------------------------|
| `MF_SMTP_NOTIFIER_LOG_LEVEL`        | Log level for SMTP Notifier (debug, info, warn, error)                     | error                    |
| `MF_JAEGER_URL`                     | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                          |
| `MF_BROKER_URL`                     | Message broker URL                                                         | nats://localhost:4222    |
| `MF_NATS_JETSTREAM_MAX_AGE`         | Max age of JetStream stream messages                                       | 168h                     |
| `MF_NATS_JETSTREAM_MAX_BYTES`       | Max size of the JetStream stream in bytes                                  | 8589934592               |
| `MF_EMAIL_HOST`                     | Mail server host                                                           | localhost                |
| `MF_EMAIL_PORT`                     | Mail server port                                                           | 25                       |
| `MF_EMAIL_USERNAME`                 | Mail server username                                                       | root                     |
| `MF_EMAIL_PASSWORD`                 | Mail server password                                                       |                          |
| `MF_EMAIL_FROM_ADDRESS`             | Email "from" address                                                       |                          |
| `MF_EMAIL_FROM_NAME`                | Email "from" name                                                          |                          |
| `MF_EMAIL_TEMPLATES_DIR`            | Path to directory containing email templates                               | .                        |
| `MF_SMTP_NOTIFIER_FROM_ADDR`        | Sender address shown in outgoing emails                                    |                          |
| `MF_HOST`                           | Frontend URL base used in the thing and rule links of emails               | http://localhost         |
| `MF_SMTP_NOTIFIER_THING_PATH`       | Frontend path of the thing page linked from emails, appended to `MF_HOST`  |                          |
| `MF_SMTP_NOTIFIER_RULE_PATH`        | Frontend path of the rule page linked from emails, appended to `MF_HOST`   |                          |
| `MF_SMTP_NOTIFIER_PORT`             | SMTP-Notifiers service HTTP port                                           | 9023                     |
| `MF_SMTP_NOTIFIER_METRICS_PORT`     | Metrics HTTP port                                                          | 9314                     |
| `MF_SMTP_NOTIFIER_SERVER_CERT`      | Path to server certificate in pem format                                   |                          |
| `MF_SMTP_NOTIFIER_SERVER_KEY`       | Path to server key in pem format                                           |                          |
| `MF_SMTP_NOTIFIER_THINGS_TLS`       | Flag that indicates if TLS should be turned on for Things gRPC             | false                    |
| `MF_SMTP_NOTIFIER_THINGS_CA_CERTS`  | Path to trusted CAs in PEM format for Things gRPC                          |                          |
| `MF_SMTP_NOTIFIER_DB_HOST`          | Database host address                                                      | localhost                |
| `MF_SMTP_NOTIFIER_DB_PORT`          | Database host port                                                         | 5432                     |
| `MF_SMTP_NOTIFIER_DB_USER`          | Database user                                                              | mainflux                 |
| `MF_SMTP_NOTIFIER_DB_PASS`          | Database password                                                          | mainflux                 |
| `MF_SMTP_NOTIFIER_DB`               | Name of the database used by the service                                   | smtp-notifiers           |
| `MF_SMTP_NOTIFIER_DB_SSL_MODE`      | Database connection SSL mode (disable, require, verify-ca, verify-full)    | disable                  |
| `MF_SMTP_NOTIFIER_DB_SSL_CERT`      | Path to the PEM encoded certificate file                                   |                          |
| `MF_SMTP_NOTIFIER_DB_SSL_KEY`       | Path to the PEM encoded key file                                           |                          |
| `MF_SMTP_NOTIFIER_DB_SSL_ROOT_CERT` | Path to the PEM encoded root certificate file                              |                          |
| `MF_SMTP_NOTIFIER_ES_URL`           | Event store URL                                                            | redis://localhost:6379/0 |
| `MF_SMTP_NOTIFIER_ES_STREAM_MAXLEN` | Approximate maximum number of entries kept in the event stream             | 100000                   |
| `MF_SMTP_NOTIFIER_ES_BUFFER_SIZE`   | Capacity of the in-memory buffer for events awaiting publishing            | 10000                    |
| `MF_THINGS_GRPC_URL`                | Things service gRPC URL                                                    | localhost:8183           |
| `MF_THINGS_GRPC_TIMEOUT`            | Things service gRPC request timeout                                        | 1s                       |

The thing and rule paths can contain the `{org_id}`, `{group_id}`, `{thing_id}` and `{rule_id}`
placeholders, e.g. `/pages/orgs/{org_id}/groups/{group_id}/devices/{thing_id}`. When a path is empty,
emails show the ID without a link.

## Usage

Starting the service will begin consuming messages from the broker. When a message arrives for a group that has notifiers with email contacts, the service sends an email to each contact via the configured SMTP server.

For more information about notifier management, see the [Notifiers service documentation](../README.md) and the [API documentation](https://mainfluxlabs.github.io/docs/swagger/).

