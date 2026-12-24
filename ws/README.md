# WebSocket adapter

WebSocket adapter provides an [WebSocket](https://en.wikipedia.org/wiki/WebSocket#:~:text=WebSocket%20is%20a%20computer%20communications,protocol%20is%20known%20as%20WebSockets.) API for sending and receiving messages through the platform.

## Configuration

The service is configured using the environment variables presented in the
following table. Note that any unset variables will be replaced with their
default values.

| Variable                      | Description                                                                | Default               |
|-------------------------------|----------------------------------------------------------------------------|-----------------------|
| `MF_WS_ADAPTER_PORT`          | Service WS port                                                            | 8190                  |
| `MF_BROKER_URL`               | Message broker instance URL                                                | nats://localhost:4222 |
| `MF_NATS_JETSTREAM_MAX_AGE`   | Max age of JetStream stream messages                                       | 168h                  |
| `MF_NATS_JETSTREAM_MAX_BYTES` | Max size of the JetStream stream in bytes                                  | 8589934592            |
| `MF_WS_ADAPTER_LOG_LEVEL`     | Log level for the WS Adapter                                               | error                 |
| `MF_WS_ADAPTER_CLIENT_TLS`    | Flag that indicates if TLS should be turned on                             | false                 |
| `MF_WS_ADAPTER_CA_CERTS`      | Path to trusted CAs in PEM format                                          |                       |
| `MF_JAEGER_URL`               | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                       |
| `MF_THINGS_GRPC_URL`          | Things service gRPC URL                                                    | localhost:8183        |
| `MF_THINGS_GRPC_TIMEOUT`      | Things service gRPC request timeout                                        | 1s                    |
| `MF_AUTH_GRPC_URL`            | Auth service gRPC URL                                                      | localhost:8181        |
| `MF_AUTH_GRPC_TIMEOUT`        | Auth service gRPC request timeout in seconds                               | 1s                    |

## Deployment

The service is distributed as Docker container. Check the [`ws-adapter`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how the service is deployed.  

Running this service outside of container requires working instance of the message broker service.
To start the service outside of the container, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the ws
make ws

# Copy binary to bin
make install

# set the environment variables and run the service
MF_Broker_URL=[Message broker instance URL] \
MF_WS_ADAPTER_PORT=[Service WS port] \
MF_WS_ADAPTER_LOG_LEVEL=[WS adapter log level] \
MF_WS_ADAPTER_CLIENT_TLS=[Flag that indicates if TLS should be turned on] \
MF_WS_ADAPTER_CA_CERTS=[Path to trusted CAs in PEM format] \
MF_JAEGER_URL=[Jaeger server URL] \
MF_THINGS_GRPC_URL=[Things service gRPC URL] \
MF_THINGS_GRPC_TIMEOUT=[Things service gRPC request timeout] \
MF_AUTH_GRPC_URL=[Auth service gRPC URL] \
MF_AUTH_GRPC_TIMEOUT=[Auth service gRPC request timeout] \
$GOBIN/mainfluxlabs-ws
```

## Usage

Authentication is provided via the `Authorization` header or query parameters for browser clients that cannot set headers:
* **Thing key**: `Authorization: Thing <thing_key>` or `?key=<key>&keyType=<type>`
* **User bearer token**: `Authorization: Bearer <user_token>` or `?token=<user_token>`

### Publishing messages

Connect to `/messages` or `/messages/<subtopic>` using a thing key:

```
ws://localhost:8190/messages?key=<thing_key>&keyType=<key_type>
ws://localhost:8190/messages/sensors/temperature?key=<thing_key>&keyType=<key_type>
```

Once connected, each message sent over the socket is published to the platform.

The connection also receives the thing's own messages with the same subtopic, i.e. those on the `things.<thing_id>.messages.<subtopic>` subject. A subtopic part can be the wildcard `*` or `>`, which matches only within the thing's own messages. Each connection is subscribed independently, so several connections of the same thing don't affect each other.

The subtopic `webrtc` and every subtopic starting with `webrtc.` (`webrtc.offer`, `webrtc.candidate`, `webrtc.config`) are reserved for WebRTC signaling. Such messages are delivered unmodified only to the WebRTC service. They are not stored, and they are not passed to rules or webhooks. See the WebRTC service README.

### Sending commands

Connect to `/things/<thing_id>/commands` or `/groups/<group_id>/commands` using a thing key or user bearer token:

```
ws://localhost:8190/things/<thing_id>/commands?key=<thing_key>&keyType=<key_type>
ws://localhost:8190/groups/<group_id>/commands?token=<user_token>
```

Both endpoints support an optional subtopic:

```
ws://localhost:8190/things/<thing_id>/commands/firmware
ws://localhost:8190/groups/<group_id>/commands/config/network
```

Once connected, each message sent over the socket is published as a command to the target thing or group.