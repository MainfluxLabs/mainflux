# Converters Service

The Converters service accepts CSV and JSON file uploads and publishes the parsed records as SenML or JSON messages to the platform on behalf of a thing. It is designed for bulk historical data ingestion — common in migration scenarios or periodic batch uploads from data-logging devices.

The service authenticates the request using the thing's internal key and publishes messages to NATS using the same subject scheme as live messages, so the data flows through the normal consumer pipeline.

Large files are processed in batches of 50,000 records. A 30-second pause is inserted between batches to avoid overwhelming downstream consumers.

## CSV Formats

### SenML (`POST /csv?to=senml`)

| Row       | First column                                   | Remaining columns                 |
|-----------|------------------------------------------------|-----------------------------------|
| Header    | Ignored (placeholder for the timestamp column) | Measurement names (string)        |
| Data rows | Unix timestamp as a floating-point number      | Floating-point measurement values |

Each data row produces one SenML record per measurement column with fields `n` (name), `v` (value), and `t` (timestamp).

### JSON (`POST /csv?to=json`)

| Row       | Content                                                                                                                                |
|-----------|----------------------------------------------------------------------------------------------------------------------------------------|
| Header    | Column names. Must include the column configured as the time field in the thing's profile; other columns become arbitrary JSON fields. |
| Data rows | Values are parsed as floating-point numbers where possible; otherwise kept as strings.                                                 |

Each data row produces one JSON object keyed by column name.

## JSON Formats

### SenML (`POST /json?to=senml`)

Input is a JSON array of objects. Each object must contain a `t` key (Unix timestamp as a floating-point number) and one or more measurement keys with numeric values.

| Key | Type    | Description                             |
|-----|---------|-----------------------------------------|
| `t` | float64 | Unix timestamp                          |
| `*` | float64 | Measurement name → floating-point value |

Each object produces one SenML record per measurement key with fields `n` (name), `v` (value), and `t` (timestamp).

Example file (`readings.json`):

```json
[
  {"t": 1709635200.0, "voltage": 120.1, "current": 1.2},
  {"t": 1709635260.0, "voltage": 119.8, "current": 1.3}
]
```

### JSON (`POST /json?to=json`)

Input is a JSON array of objects. The key configured as the time field in the thing's profile transformer is parsed as a numeric Unix timestamp and stored as `Created` in the payload. All other keys are included as-is.

| Key             | Type   | Description                                           |
|-----------------|--------|-------------------------------------------------------|
| `<time_field>`  | float64 | Becomes `Created` in the published payload           |
| `*`             | any    | Other fields passed through unchanged                 |

Example file (`events.json`), assuming `time_field` is set to `time` in the profile transformer config:

```json
[
  {"time": 1709635200.0, "temperature": 21.5, "humidity": 60, "status": "ok"},
  {"time": 1709635260.0, "temperature": 22.1, "humidity": 58, "status": "ok"}
]
```

## Configuration

The service is configured using the environment variables presented in the following table. Note that any unset variables will be replaced with their default values.

| Variable                      | Description                                                                | Default               |
|-------------------------------|----------------------------------------------------------------------------|-----------------------|
| `MF_CONVERTERS_LOG_LEVEL`     | Log level for the Converters service (debug, info, warn, error)            | error                 |
| `MF_CONVERTERS_PORT`          | Converters service HTTP port                                               | 8180                  |
| `MF_CONVERTERS_METRICS_PORT`  | Metrics HTTP port                                                          | 9317                  |
| `MF_JAEGER_URL`               | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                       |
| `MF_BROKER_URL`               | Message broker instance URL                                                | nats://localhost:4222 |
| `MF_NATS_JETSTREAM_MAX_AGE`   | Max age of JetStream stream messages                                       | 168h                  |
| `MF_NATS_JETSTREAM_MAX_BYTES` | Max size of the JetStream stream in bytes                                  | 8589934592            |
| `MF_CONVERTERS_CLIENT_TLS`    | Flag that indicates if TLS should be turned on                             | false                 |
| `MF_CONVERTERS_CA_CERTS`      | Path to trusted CAs in PEM format                                          |                       |
| `MF_THINGS_GRPC_URL`          | Things service gRPC URL                                                    | localhost:8183        |
| `MF_THINGS_GRPC_TIMEOUT`      | Things service gRPC request timeout                                        | 1s                    |

## Deployment

The service itself is distributed as Docker container. Check the [`converters`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# Compile the converters service
make converters

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_CONVERTERS_LOG_LEVEL=[Converters log level] \
MF_CONVERTERS_PORT=[Converters service HTTP port] \
MF_CONVERTERS_METRICS_PORT=[Metrics HTTP port] \
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_THINGS_GRPC_TIMEOUT=[Things service gRPC request timeout] \
$GOBIN/mainfluxlabs-converters
```

## Usage

Requests must be authenticated using one of the following headers:

- `Authorization: Thing <key>` — Thing's internal key
- `Authorization: External <key>` — Thing's external key

Requests must use `Content-Type: multipart/form-data`. The maximum accepted file size is 32 MB.

```bash
# Convert and publish a CSV file as SenML messages
curl -X POST "http://localhost/converters/csv?to=senml" \
  -H "Authorization: Thing <thing_key>" \
  -F "file=@/path/to/data.csv"

# Convert and publish a CSV file as JSON messages
curl -X POST "http://localhost/converters/csv?to=json" \
  -H "Authorization: Thing <thing_key>" \
  -F "file=@/path/to/data.csv"

# Convert and publish a JSON file as SenML messages
curl -X POST "http://localhost/converters/json?to=senml" \
  -H "Authorization: Thing <thing_key>" \
  -F "file=@/path/to/data.json"

# Convert and publish a JSON file as JSON messages
curl -X POST "http://localhost/converters/json?to=json" \
  -H "Authorization: Thing <thing_key>" \
  -F "file=@/path/to/data.json"
```

For the full HTTP API reference, see the [OpenAPI specification](https://mainfluxlabs.github.io/docs/swagger/).
