# Kafka forwarder

Kafka forwarder consumes every message published on the Mainflux message broker and
forwards it to a topic of an external Apache Kafka cluster.

## Records

Every record is keyed by the ID of the thing that published the message, so all records of
one thing land on the same partition and keep their order.

The record value depends on `MF_KAFKA_FORWARDER_FORMAT`:

| Format     | Records per message | Value                                                                                   |
|------------|---------------------|-----------------------------------------------------------------------------------------|
| `json`     | One per measurement | JSON object: the JSON message (`created`, `subtopic`, `thing_id`, `protocol`, `payload`) for JSON payloads, the SenML message otherwise |
| `protobuf` | One                 | The serialized `protomfx.Message`, as defined in `pkg/proto/mfx.proto`                    |

## Delivery

The service reads messages from the broker in batches through its own durable consumers, so
messages published while it is down are forwarded once it starts. Each batch is written to Kafka
synchronously and must be acknowledged by all in-sync replicas. Only then are the messages
acknowledged on the broker; if the write fails they are redelivered after
`MF_KAFKA_FORWARDER_RETRY_DELAY`, so no message is lost while Kafka is unreachable.

Delivery is at-least-once: a batch that Kafka partially accepted is retried as a whole, so
Kafka consumers may see duplicates. A message that cannot be decoded or encoded is logged and
dropped without blocking the rest of its batch.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                             | Description                                                          | Default               |
|--------------------------------------|----------------------------------------------------------------------|-----------------------|
| `MF_BROKER_URL`                      | Message broker instance URL                                          | nats://localhost:4222 |
| `MF_KAFKA_FORWARDER_LOG_LEVEL`       | Log level for the service (debug, info, warn, error)                 | error                 |
| `MF_KAFKA_FORWARDER_HTTP_PORT`       | Service HTTP port (health check and metrics)                         | 9034                  |
| `MF_KAFKA_FORWARDER_BROKERS`         | Comma-separated bootstrap servers of the Kafka cluster               | localhost:9092        |
| `MF_KAFKA_FORWARDER_TOPIC`           | Kafka topic the records are written to                               | mainflux.messages     |
| `MF_KAFKA_FORWARDER_FORMAT`          | Record value format (json, protobuf)                                 | json                  |
| `MF_KAFKA_FORWARDER_BATCH_SIZE`      | Maximum number of broker messages forwarded in one batch             | 100                   |
| `MF_KAFKA_FORWARDER_BATCH_TIMEOUT`   | Time after which an incomplete batch is sent                         | 100ms                 |
| `MF_KAFKA_FORWARDER_RETRY_DELAY`     | Delay before a batch that Kafka rejected is redelivered              | 5s                    |
| `MF_KAFKA_FORWARDER_WRITE_TIMEOUT`   | Timeout of a single batch write                                      | 10s                   |
| `MF_KAFKA_FORWARDER_DIAL_TIMEOUT`    | Timeout of a connection attempt to a Kafka broker                    | 10s                   |
| `MF_KAFKA_FORWARDER_SASL_MECHANISM`  | SASL mechanism (none, plain, scram-sha-256, scram-sha-512)           | none                  |
| `MF_KAFKA_FORWARDER_USERNAME`        | SASL username                                                        |                       |
| `MF_KAFKA_FORWARDER_PASSWORD`        | SASL password                                                        |                       |
| `MF_KAFKA_FORWARDER_CLIENT_TLS`      | Flag that indicates if TLS should be turned on for Kafka connections | false                 |
| `MF_KAFKA_FORWARDER_CA_CERTS`        | Path to trusted CAs in PEM format; system CAs are used when unset    |                       |
| `MF_KAFKA_FORWARDER_TLS_SKIP_VERIFY` | Flag that disables verification of the Kafka broker certificate      | false                 |

## Deployment

The service is distributed as a Docker container. The addon composition starts it together with a
single-node Kafka broker and a one-shot `kafka-init` job that creates the topic with
`MF_KAFKA_PARTITIONS` partitions before the forwarder starts:

```bash
docker-compose -f docker/docker-compose.yml -f docker/addons/kafka-forwarder/docker-compose.yml up
```

The broker is reachable from other containers on `kafka:${MF_KAFKA_PORT}` and from the host on
`localhost:${MF_KAFKA_EXTERNAL_PORT}`, so forwarded records can be inspected with:

```bash
docker exec mainfluxlabs-kafka /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9094 --topic mainflux.messages --from-beginning --property print.key=true
```

| Variable                 | Description                                                    | Default |
|--------------------------|----------------------------------------------------------------|---------|
| `MF_KAFKA_VERSION`       | `apache/kafka` image tag                                       | 3.9.0   |
| `MF_KAFKA_PORT`          | Broker port inside the Docker network                          | 9092    |
| `MF_KAFKA_EXTERNAL_PORT` | Broker port exposed to the host                                | 9094    |
| `MF_KAFKA_PARTITIONS`    | Number of partitions of the topic created by `kafka-init`     | 3       |

To forward to an existing cluster instead, point `MF_KAFKA_FORWARDER_BROKERS` at it, make sure the
topic exists there, and start only the forwarder:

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
MF_KAFKA_FORWARDER_BROKERS=[Kafka bootstrap servers] \
MF_KAFKA_FORWARDER_TOPIC=[Kafka topic] \
$GOBIN/mainfluxlabs-kafka-forwarder
```

## Usage

Starting the service will start consuming messages and forwarding them to the configured topic.
