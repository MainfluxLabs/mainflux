# Kafka forwarder

Kafka forwarder consumes the messages of things whose profile has `kafka_enabled` set and
forwards them to an external Apache Kafka cluster, with a separate topic for every org.

Adapters publish a message to the `kafka` subject of the message broker when the profile config
of its thing has `"kafka_enabled": true`, independently of `write_enabled`, `rule_enabled` and
`webhook_enabled`. The flag is off by default, so forwarding is enabled per profile, for example
from the UI or with `PUT /profiles/<profile_id>`.

## Topics

The forwarder looks up the org of the thing that published each message through the things
service, and writes the message to the topic `<MF_KAFKA_FORWARDER_TOPIC_PREFIX>.<org_id>`.
The group of every thing and the org of every group are cached. The cache is cleared from the
things event stream (`MF_KAFKA_FORWARDER_ES_URL`) when a thing is moved to another group or
removed, or when a group is removed, so a thing moved to another org is forwarded to the topic
of its new org once the forwarder receives the event.
`MF_KAFKA_FORWARDER_ORGS` limits forwarding to the listed org IDs; messages of other orgs are
acknowledged and skipped. When it is empty, the messages of all orgs are forwarded.

Because every org has its own topic, access can be split with Kafka ACLs: grant each org's
Kafka principal read access to its own topic only, and grant the operator a prefixed ACL on
`<MF_KAFKA_FORWARDER_TOPIC_PREFIX>.` to read every org, for example with a consumer subscribed
to the pattern `mainflux\.messages\..*`.

The forwarder creates a missing topic the first time it forwards a message of its org, and again
after the topic is deleted from Kafka, with
`MF_KAFKA_FORWARDER_TOPIC_PARTITIONS` partitions and `MF_KAFKA_FORWARDER_TOPIC_REPLICATION_FACTOR`
replicas (-1 uses the broker defaults). This needs permission to create topics; on clusters
where the forwarder's principal lacks it, the failure is logged, the topics must be created by
the operator, and messages are retried until they are.

## Records

Every record is keyed by the ID of the thing that published the message, so all records of
one thing land on the same partition of its org's topic, in publish order as long as writes
succeed. A message that is retried can arrive after newer messages of the same thing.

The record value depends on `MF_KAFKA_FORWARDER_FORMAT`:

| Format     | Records per message | Value                                                                                   |
|------------|---------------------|-----------------------------------------------------------------------------------------|
| `json`     | One per measurement | JSON object: the JSON message (`created`, `subtopic`, `thing_id`, `protocol`, `payload`) for JSON payloads, the SenML message otherwise |
| `protobuf` | One                 | The serialized `protomfx.Message`, as defined in `pkg/proto/mfx.proto`                    |

## Delivery

The service reads messages from the broker in batches through its own durable consumer, so
messages published while it is down are forwarded once it starts. Each batch is written to Kafka
synchronously and must be acknowledged by all in-sync replicas. Only then are the messages
acknowledged on the broker; if the write fails they are redelivered after
`MF_KAFKA_FORWARDER_RETRY_DELAY`, so no message is lost while Kafka is unreachable for less
than the broker's retention. The broker redelivers a message that is not acknowledged within
twice the longest possible write, derived from `MF_KAFKA_FORWARDER_WRITE_TIMEOUT` (88s by
default), so slow writes are not duplicated. Messages older than `MF_NATS_JETSTREAM_MAX_AGE`, or beyond
`MF_NATS_JETSTREAM_MAX_BYTES`, are discarded by the broker before they can be forwarded.

The messages of a batch are written to the topic of each org separately, so a topic that cannot
be written only delays the messages of its own org. When Kafka accepts only part of a write, only
the messages with rejected records are retried. Delivery is at-least-once: a message is retried
as a whole, so Kafka consumers may see duplicates of the records it already wrote. Messages are
also redelivered while the things service is unreachable. Retried messages are not held back
from newer ones, so Kafka consumers that need strict ordering should order records by their
timestamp (`created`, or `time` for SenML). A message that cannot be decoded or encoded, whose
thing no longer exists, or whose record exceeds the maximum message size of the forwarder
(1 MiB) or of the Kafka broker or topic (`max.message.bytes`), is logged and dropped without
blocking the rest of its batch.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                                      | Description                                                           | Default               |
|-----------------------------------------------|-----------------------------------------------------------------------|-----------------------|
| `MF_BROKER_URL`                               | Message broker instance URL                                           | nats://localhost:4222 |
| `MF_NATS_JETSTREAM_MAX_AGE`                   | Max age of JetStream stream messages                                  | 168h                  |
| `MF_NATS_JETSTREAM_MAX_BYTES`                 | Max size of the JetStream stream in bytes                             | 8589934592            |
| `MF_KAFKA_FORWARDER_LOG_LEVEL`                | Log level for the service (debug, info, warn, error)                  | error                 |
| `MF_KAFKA_FORWARDER_HTTP_PORT`                | Service HTTP port (health check and metrics)                          | 9035                  |
| `MF_JAEGER_URL`                               | Jaeger server URL                                                     |                       |
| `MF_KAFKA_FORWARDER_CLIENT_TLS`               | Flag that indicates if TLS should be turned on for gRPC connections   | false                 |
| `MF_KAFKA_FORWARDER_CA_CERTS`                 | Path to trusted CAs in PEM format for gRPC connections                |                       |
| `MF_THINGS_GRPC_URL`                          | Things service gRPC URL                                               | localhost:8183        |
| `MF_THINGS_GRPC_TIMEOUT`                      | Things service gRPC request timeout                                   | 1s                    |
| `MF_KAFKA_FORWARDER_BROKERS`                  | Comma-separated bootstrap servers of the Kafka cluster                | localhost:9092        |
| `MF_KAFKA_FORWARDER_TOPIC_PREFIX`             | Prefix of the per-org topics, which are named `<prefix>.<org_id>`     | mainflux.messages     |
| `MF_KAFKA_FORWARDER_TOPIC_PARTITIONS`         | Partitions of topics created by the forwarder (-1 for broker default) | -1                    |
| `MF_KAFKA_FORWARDER_TOPIC_REPLICATION_FACTOR` | Replication factor of created topics (-1 for broker default)          | -1                    |
| `MF_KAFKA_FORWARDER_ORGS`                     | Comma-separated IDs of the orgs to forward; empty forwards all orgs   |                       |
| `MF_KAFKA_FORWARDER_FORMAT`                   | Record value format (json, protobuf)                                  | json                  |
| `MF_KAFKA_FORWARDER_BATCH_SIZE`               | Maximum number of broker messages forwarded in one batch              | 100                   |
| `MF_KAFKA_FORWARDER_BATCH_TIMEOUT`            | Time after which an incomplete batch is sent                          | 100ms                 |
| `MF_KAFKA_FORWARDER_RETRY_DELAY`              | Delay before a batch that Kafka rejected is redelivered               | 5s                    |
| `MF_KAFKA_FORWARDER_WRITE_TIMEOUT`            | Timeout of a single batch write                                       | 10s                   |
| `MF_KAFKA_FORWARDER_DIAL_TIMEOUT`             | Timeout of a connection attempt to a Kafka broker                     | 10s                   |
| `MF_KAFKA_FORWARDER_SASL_MECHANISM`           | SASL mechanism (none, plain, scram-sha-256, scram-sha-512)            | none                  |
| `MF_KAFKA_FORWARDER_USERNAME`                 | SASL username                                                         |                       |
| `MF_KAFKA_FORWARDER_PASSWORD`                 | SASL password                                                         |                       |
| `MF_KAFKA_FORWARDER_KAFKA_TLS`                | Flag that indicates if TLS should be turned on for Kafka connections  | false                 |
| `MF_KAFKA_FORWARDER_KAFKA_CA_CERTS`           | Path to trusted CAs in PEM format; system CAs are used when unset     |                       |
| `MF_KAFKA_FORWARDER_KAFKA_TLS_SKIP_VERIFY`    | Flag that disables verification of the Kafka broker certificate       | false                 |
| `MF_KAFKA_FORWARDER_ES_URL`                   | Event store (Redis) URL the service subscribes to                     | redis://localhost:6379/0 |

## Deployment

Every service that connects to the message broker sets the subjects of the shared stream, and
only versions that include the `kafka` subject keep it. Upgrade all services together: while an
older service is running, publishing a message of a profile with `kafka_enabled` fails.

The service is distributed as a Docker container. The addon composition starts it together with a
single-node Kafka broker, whose topics get `MF_KAFKA_PARTITIONS` partitions by default:

```bash
docker-compose -f docker/docker-compose.yml -f docker/addons/kafka-forwarder/docker-compose.yml up
```

The broker is reachable from other containers on `kafka:${MF_KAFKA_PORT}` and from the host on
`localhost:${MF_KAFKA_EXTERNAL_PORT}`, so forwarded records can be inspected with:

```bash
docker exec mainfluxlabs-kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9094 --include 'mainflux\.messages\..*' --from-beginning --property print.key=true
```

| Variable                 | Description                                                    | Default |
|--------------------------|----------------------------------------------------------------|---------|
| `MF_KAFKA_VERSION`       | `apache/kafka` image tag                                       | 3.9.0   |
| `MF_KAFKA_PORT`          | Broker port inside the Docker network                          | 9092    |
| `MF_KAFKA_EXTERNAL_PORT` | Broker port exposed to the host                                | 9094    |
| `MF_KAFKA_PARTITIONS`    | Default number of partitions of new topics                     | 3       |

To forward to an existing cluster instead, point `MF_KAFKA_FORWARDER_BROKERS` at it and start only
the forwarder:

```bash
docker-compose -f docker/docker-compose.yml -f docker/addons/kafka-forwarder/docker-compose.yml up --no-deps kafka-forwarder
```

To start the service outside of the container, execute the following shell script:

```bash
# download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the kafka-forwarder
make kafka-forwarder

# copy binary to bin
make install

# Set the environment variables and run the service
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_KAFKA_FORWARDER_BROKERS=[Kafka bootstrap servers] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_KAFKA_FORWARDER_ORGS=[Comma-separated org IDs, empty for all orgs] \
MF_KAFKA_FORWARDER_ES_URL=[Event store URL] \
$GOBIN/mainfluxlabs-kafka-forwarder
```

## Usage

Starting the service will start consuming messages and forwarding them to the topics of their orgs.
Set `"kafka_enabled": true` in the config of the profiles whose messages should be forwarded.
