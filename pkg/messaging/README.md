# Messaging

`messaging` package defines `Publisher`, `Subscriber` and an aggregate `Pubsub` interface.

`Subscriber` interface defines methods used to subscribe to a message broker such as MQTT or NATS or RabbitMQ.

`Publisher` interface defines methods used to publish messages to a message broker such as MQTT or NATS or RabbitMQ.

`Pubsub` interface is composed of `Publisher` and `Subscriber` interface and can be used to send messages to as well as to receive messages from a message broker.

## NATS JetStream stream

All NATS subjects are stored in a single JetStream stream named `mainflux`. Every service that connects to NATS creates the stream if it is missing, and updates it on start when its subjects or retention limits differ from the configured ones. The limits are set with these variables, which must have the same values in every service:

| Variable                 | Description                                        | Default    |
| ------------------------ | -------------------------------------------------- | ---------- |
| `MF_NATS_JETSTREAM_MAX_AGE`| Max age of stream messages; `0` disables the limit | 168h       |
| `MF_NATS_JETSTREAM_MAX_BYTES`| Max stream size in bytes; `0` disables the limit   | 8589934592 |

When a limit is reached the oldest messages are discarded, so publishing keeps working. `MF_NATS_JETSTREAM_MAX_BYTES` must stay below the server's `max_file_store`, or the stream cannot be created or updated.

Durable consumers start with deliver policy `new`: a new consumer receives only messages published after it subscribes, and an existing consumer resumes from its ack position. A durable consumer created earlier with another deliver policy is deleted and recreated with `new`, dropping its unprocessed messages.

Things to keep in mind:

- Applying limits to an existing stream immediately deletes the messages that exceed them, including messages a lagging consumer has not processed yet.
- A consumer that is down for longer than `MF_NATS_JETSTREAM_MAX_AGE` misses the messages that expired in that time.
- Devices receive only the commands published while they are subscribed. Commands for offline devices are delivered through shadows, which publish the pending delta again after the device reports.
- A newly deployed writer stores only messages published after it starts.
- Retention only applies to the stream: writers, alarms and other services keep their data in their own databases.
