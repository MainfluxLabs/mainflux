# Modbus Service

The Modbus service manages Modbus TCP clients for things and groups. Each client connects to a Modbus TCP device on a schedule. A read client reads the configured registers or coils, and a write client writes the configured values and reads them back; both publish the values as a JSON message on behalf of the associated thing.

## Modbus Clients

A Modbus client defines the connection parameters, schedule, and data fields to read from or write to a Modbus TCP device.

| Field           | Description                                                  |
| --------------- | ------------------------------------------------------------ |
| `id`            | Unique client identifier (UUID)                              |
| `group_id`      | ID of the group the client belongs to                        |
| `thing_id`      | ID of the thing the client is associated with                |
| `name`          | Human-readable client name                                   |
| `ip_address`    | IP address of the Modbus TCP device                          |
| `port`          | TCP port of the Modbus device (default Modbus port is `502`) |
| `slave_id`      | Modbus slave/unit ID (0–255)                                 |
| `function_code` | Modbus read or write function code (see below)               |
| `scheduler`     | Schedule configuration (see below)                           |
| `data_fields`   | List of registers or coils to read or write (see below)      |
| `metadata`      | Arbitrary key-value pairs for custom attributes              |

### Function Codes

| Value                   | Modbus Code | Description                                 |
| ----------------------- | ----------- | ------------------------------------------- |
| `ReadCoils`             | 0x01        | Read output coils (digital output)          |
| `ReadDiscreteInputs`    | 0x02        | Read discrete inputs (digital input)        |
| `ReadHoldingRegisters`  | 0x03        | Read holding registers (read/write analog)  |
| `ReadInputRegisters`    | 0x04        | Read input registers (read-only analog)     |
| `WriteCoils`            | 0x05, 0x0F  | Write output coils (digital output)         |
| `WriteHoldingRegisters` | 0x06, 0x10  | Write holding registers (read/write analog) |

A client with a write function code writes the `value` of each data field on every scheduled run, then reads the written registers or coils back and publishes them in the same format as a read client. Adjacent fields are written in one request; a block of one coil or register uses 0x05 or 0x06, and a longer block uses 0x0F or 0x10. `WriteCoils` fields must have the `bool` type, and `string` fields are not writable.

### Scheduler

The `scheduler` object controls when the client reads from or writes to the device.

| Field       | Description                                                                                                                                                            |
| ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `frequency` | Frequency: `once`, `minutely`, `hourly`, `daily`, or `weekly`                                                                                                          |
| `time_zone` | IANA timezone name (e.g. `Europe/Berlin`, `UTC`)                                                                                                                       |
| `date_time` | Date and time in `YYYY-MM-DD HH:MM` format (e.g. `2026-03-25 14:30`). Required when `frequency` is `once`; ignored otherwise. Must be at least 1 minute in the future. |
| `minute`    | Minute interval (1–59). Used with `minutely` frequency                                                                                                                 |
| `hour`      | Hour interval (1–23). Used with `hourly` frequency                                                                                                                     |
| `day_time`  | Time of day in `HH:MM` format. Used with `daily` frequency                                                                                                             |
| `week`      | Weekly schedule: `{ days: [...], time: "HH:MM" }`. Days must be from `SUN`, `MON`, `TUE`, `WED`, `THU`, `FRI`, `SAT`. Used with `weekly` frequency                     |

### Data Fields

Each entry in `data_fields` describes a single register or coil to read or write.

| Field        | Description                                                                                                           |
| ------------ | --------------------------------------------------------------------------------------------------------------------- |
| `name`       | Field name used as the JSON key in the published message                                                              |
| `type`       | Data type: `bool`, `int16`, `uint16`, `int32`, `uint32`, `float32`, or `string`                                       |
| `unit`       | Optional unit label (e.g. `°C`, `%`)                                                                                  |
| `scale`      | Optional multiplier applied to the raw numeric value before publishing                                                |
| `byte_order` | Multi-byte word order: `ABCD` (big-endian), `DCBA` (little-endian), `CDAB` (PDP/middle-endian), `BADC` (byte-swapped) |
| `address`    | Starting register or coil address                                                                                     |
| `length`     | Register count. For numeric types this is calculated automatically from `type`; set manually for `string` fields only |
| `value`      | Value written by a write client: boolean for `bool`, numeric otherwise. Required for write function codes             |

The read result is published as a JSON object keyed by field `name`, for example:

```json
{"temperature": 23.5, "humidity": 61}
```

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                      | Description                                                                | Default                  |
| ----------------------------- | -------------------------------------------------------------------------- | ------------------------ |
| `MF_MODBUS_LOG_LEVEL`         | Log level for the Modbus service (debug, info, warn, error)                | error                    |
| `MF_BROKER_URL`               | Message broker instance URL                                                | nats://localhost:4222    |
| `MF_NATS_JETSTREAM_MAX_AGE`   | Max age of JetStream stream messages                                       | 168h                     |
| `MF_NATS_JETSTREAM_MAX_BYTES` | Max size of the JetStream stream in bytes                                  | 8589934592               |
| `MF_MODBUS_HTTP_PORT`         | Modbus service HTTP port                                                   | 9028                     |
| `MF_MODBUS_METRICS_PORT`      | Metrics HTTP port                                                          | 9323                     |
| `MF_JAEGER_URL`               | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                          |
| `MF_MODBUS_DB_HOST`           | Database host address                                                      | localhost                |
| `MF_MODBUS_DB_PORT`           | Database host port                                                         | 5432                     |
| `MF_MODBUS_DB_USER`           | Database user                                                              | mainflux                 |
| `MF_MODBUS_DB_PASS`           | Database password                                                          | mainflux                 |
| `MF_MODBUS_DB`                | Name of the database used by the service                                   | modbus                   |
| `MF_MODBUS_DB_SSL_MODE`       | Database connection SSL mode (disable, require, verify-ca, verify-full)    | disable                  |
| `MF_MODBUS_DB_SSL_CERT`       | Path to the PEM encoded certificate file                                   |                          |
| `MF_MODBUS_DB_SSL_KEY`        | Path to the PEM encoded key file                                           |                          |
| `MF_MODBUS_DB_SSL_ROOT_CERT`  | Path to the PEM encoded root certificate file                              |                          |
| `MF_MODBUS_CLIENT_TLS`        | Flag that indicates if TLS should be turned on                             | false                    |
| `MF_MODBUS_CA_CERTS`          | Path to trusted CAs in PEM format                                          |                          |
| `MF_MODBUS_SERVER_CERT`       | Path to server certificate in PEM format                                   |                          |
| `MF_MODBUS_SERVER_KEY`        | Path to server key in PEM format                                           |                          |
| `MF_THINGS_GRPC_URL`          | Things service gRPC URL                                                    | localhost:8183           |
| `MF_THINGS_GRPC_TIMEOUT`      | Things service gRPC request timeout                                        | 1s                       |
| `MF_MODBUS_ES_URL`            | Event store URL                                                            | redis://localhost:6379/0 |
| `MF_MODBUS_ES_STREAM_MAXLEN`  | Approximate maximum number of entries kept in the event stream             | 100000                   |
| `MF_MODBUS_ES_BUFFER_SIZE`    | Capacity of the in-memory buffer for events awaiting publishing            | 10000                    |

## Deployment

The service itself is distributed as Docker container. Check the [`modbus`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the modbus service
make modbus

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_MODBUS_LOG_LEVEL=[Modbus log level] \
MF_BROKER_URL=[Message broker instance URL] \
MF_NATS_JETSTREAM_MAX_AGE=[Max age of JetStream stream messages] \
MF_NATS_JETSTREAM_MAX_BYTES=[Max size of the JetStream stream in bytes] \
MF_MODBUS_HTTP_PORT=[Modbus service HTTP port] \
MF_MODBUS_METRICS_PORT=[Metrics HTTP port] \
MF_MODBUS_DB_HOST=[Database host address] \
MF_MODBUS_DB_PORT=[Database host port] \
MF_MODBUS_DB_USER=[Database user] \
MF_MODBUS_DB_PASS=[Database password] \
MF_MODBUS_DB=[Modbus database name] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_THINGS_GRPC_TIMEOUT=[Things service gRPC request timeout] \
$GOBIN/mainfluxlabs-modbus
```

## Usage

### Creating clients (`POST /things/{thingId}/clients`, `Content-Type: application/json`)

A JSON array of client objects (see fields above), each with `data_fields` given inline. Multiple clients can be created in one request.

```bash
curl -X POST http://localhost:9028/things/<thingId>/clients \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '[{"name":"pump-1","ip_address":"10.0.0.5","port":"502","slave_id":1,"function_code":"ReadHoldingRegisters","scheduler":{"frequency":"minutely","minute":5,"time_zone":"UTC"},"data_fields":[{"name":"temperature","type":"float32","byte_order":"ABCD","address":0}]}]'
```

Importing a client creates a single client whose connection info is given as a `client` form field (JSON, same shape as above without `data_fields`) and whose `data_fields` are parsed from an uploaded `file` part. Meant for a client with many registers, so they don't have to be entered one by one through a form. Both import endpoints require `Content-Type: multipart/form-data`.

### Importing a client with a CSV file (`POST /things/{thingId}/clients/csv`)

The file needs a header row naming columns, one row per register; header names are matched case-insensitively and unknown columns are ignored. `type` and `byte_order` values are also matched case-insensitively (e.g. `Float32`, `FLOAT32`, and `float32` are equivalent) — this only normalizes casing, not vendor type names that differ from ours entirely (see below).

| Column       | Maps to                    | Required                                                         |
| ------------ | -------------------------- | ---------------------------------------------------------------- |
| `name`       | `data_fields[].name`       | yes                                                              |
| `type`       | `data_fields[].type`       | yes                                                              |
| `unit`       | `data_fields[].unit`       | no                                                               |
| `scale`      | `data_fields[].scale`      | no                                                               |
| `byte_order` | `data_fields[].byte_order` | no                                                               |
| `address`    | `data_fields[].address`    | yes                                                              |
| `length`     | `data_fields[].length`     | only for `string` type — derived automatically for numeric types |

```csv
name,type,unit,scale,byte_order,address,length
temperature,float32,celsius,0.1,ABCD,0,
humidity,float32,%,,ABCD,2,
```

```bash
curl -X POST http://localhost:9028/things/<thingId>/clients/csv \
  -H "Authorization: Bearer <token>" \
  -F 'client={"name":"pump-1","ip_address":"10.0.0.5","port":"502","slave_id":1,"function_code":"ReadHoldingRegisters","scheduler":{"frequency":"minutely","minute":5,"time_zone":"UTC"}}' \
  -F "file=@registers.csv"
```

#### Adapting a vendor register map

Modbus itself doesn't define a file format for register maps, but vendor datasheets commonly publish one with columns like `Address (hex/dec)`, `Description`, `Format`, `Unit`, `N`, `Access`, `Function Code`. To import one:

- Rename the decimal address column to `address` (the hex column isn't needed).
- Rename the description/name column to `name`.
- Rename the data-type column to `type`, translating vendor type codes to ours, e.g. `U16`→`uint16`, `S16`→`int16`, `U32`→`uint32`, `Float`→`float32`. Casing doesn't matter (`Float32` and `FLOAT32` both work), but the word itself still needs to match one of ours — `Float` alone isn't `float32`.
- `Function Code` in particular is set once via the `client` field, not per register, so a register map spanning more than one function code needs to be split into separate imports (see [Function Codes](#function-codes) above).

### Importing a client with a JSON file (`POST /things/{thingId}/clients/json`)

The file is a JSON array of data field objects, same shape as `data_fields` above. `type` and `byte_order` values are matched case-insensitively, same as the CSV import.

```bash
curl -X POST http://localhost:9028/things/<thingId>/clients/json \
  -H "Authorization: Bearer <token>" \
  -F 'client={"name":"pump-1","ip_address":"10.0.0.5","port":"502","slave_id":1,"function_code":"ReadHoldingRegisters","scheduler":{"frequency":"minutely","minute":5,"time_zone":"UTC"}}' \
  -F 'file=[{"name":"temperature","type":"float32","byte_order":"ABCD","address":0}]'
```

For the full HTTP API reference, see the [OpenAPI specification](https://mainfluxlabs.github.io/docs/swagger/).
