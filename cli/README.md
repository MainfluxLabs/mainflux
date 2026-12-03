# Mainflux CLI
## Build
From the project root:
```bash
make cli
```

## Usage
### Remote deployment
The `--url` flag derives every service URL from the deployment base URL, and an explicitly set service URL flag takes precedence.
```bash
mainfluxlabs-cli --url https://example.com things get all <user_token>
```

### Service
#### Get Mainflux Things services Health Check
```bash
mainfluxlabs-cli health
```

### Users management
#### Create User
```bash
mainfluxlabs-cli users create <user_email> <user_password>
```

#### Login User
```bash
mainfluxlabs-cli users token <user_email> <user_password>
```

#### Retrieve User
```bash
mainfluxlabs-cli users get <user_token>
```

#### Update User Metadata
```bash
mainfluxlabs-cli users update '{"key1":"value1", "key2":"value2"}' <user_token>
```

#### Update User Password
```bash
mainfluxlabs-cli users password <old_password> <password> <user_token>
```

### System Provisioning
#### Create Group
```bash
mainfluxlabs-cli groups create '{"name":"<group_name>"}' <org_id> <user_token>
```

#### Create Thing
```bash
mainfluxlabs-cli things create '{"name":"<thing_name>","profile_id":"<profile_id>"}' <group_id> <user_token>
```

#### Create Thing with metadata
```bash
mainfluxlabs-cli things create '{"name":"<thing_name>","profile_id":"<profile_id>","metadata": {\"key1\":\"value1\"}}' <group_id> <user_token>
```

#### Bulk Provision Things
```bash
mainfluxlabs-cli provision things <file> <group_id> <user_token>
```

* `file` - A CSV or JSON file containing things
* `user_token` - A valid user auth token for the current system

#### Update Thing
```bash
mainfluxlabs-cli things update '{"name":"<new_name>","profile_id":"<profile_id>"}' <thing_id> <user_token>
```

#### Remove Thing
```bash
mainfluxlabs-cli things delete <thing_id> <user_token>
```

#### Retrieve a subset list of provisioned Things
```bash
mainfluxlabs-cli things get all <user_token>
```

#### Retrieve Thing by ID
```bash
mainfluxlabs-cli things get by-id <thing_id> <user_token>
```

#### Retrieve Things by Profile
```bash
mainfluxlabs-cli things get by-profile <profile_id> <user_token>
```

#### Retrieve Metadata by Key
```bash
mainfluxlabs-cli things metadata <thing_key>
```

#### Retrieve Thing ID by Key
```bash
mainfluxlabs-cli things identify <thing_key>
```

#### Create Profile
```bash
mainfluxlabs-cli profiles create '{"name":"<profile_name>"}' <group_id> <user_token>
```

#### Bulk Provision Profiles
```bash
mainfluxlabs-cli provision profiles <file> <group_id> <user_token>
```

* `file` - A CSV or JSON file containing profiles
* `user_token` - A valid user auth token for the current system

#### Update Profile
```bash
mainfluxlabs-cli profiles update '{"name":"<new_name>"}' <profile_id> <user_token>
```

#### Remove Profile
```bash
mainfluxlabs-cli profiles delete <profile_id> <user_token>
```

#### Retrieve a subset list of provisioned Profiles
```bash
mainfluxlabs-cli profiles get all <user_token>
```

#### Retrieve Profile by ID
```bash
mainfluxlabs-cli profiles get by-id <profile_id> <user_token>
```

#### Retrieve a Profile by Thing
```bash
mainfluxlabs-cli profiles get by-thing <thing_id> <user_token>
```

### Messaging
#### Send a message over HTTP
```bash
mainfluxlabs-cli messages send [subtopic] '[{"bn":"Dev1","n":"temp","v":20}, {"n":"hum","v":40}, {"bn":"Dev2", "n":"temp","v":20}, {"n":"hum","v":40}]' <thing_key>
```

#### Read messages over HTTP
* Read messages from a specific subtopic by adding a flag `-s=<subtopic>`
* Reading SenML messages is the default. To read JSON messages add the flag `-f=json`
* Setting the `by-admin` flag allows the admin to list all messages of a certain format, from all things
* If `by-admin` is set, `auth_token` will be `admin_token`, otherwise `auth_token` is `thing_key`
```bash
mainfluxlabs-cli messages read [by-admin] <auth_token>
```

### Groups
#### Create Group
```bash
mainfluxlabs-cli groups create '{"name":"<group_name>","description":"<description>","metadata":{"key":"value",...}}' <org_id> <user_token>
```

#### Delete Group
```bash
mainfluxlabs-cli groups delete <group_id> <user_token>
```

#### Get Group by ID
```bash
mainfluxlabs-cli groups get <group_id> <user_token>
```

#### List all Groups
```bash
mainfluxlabs-cli groups get all <user_token>
```

#### Update Group
```bash
mainfluxlabs-cli groups update '{"name":"<new_name>"}' <group_id> <user_token>
```

#### List Things by Group
```bash
mainfluxlabs-cli groups things <group_id> <user_token>
```

#### View Group by Thing
```bash
mainfluxlabs-cli groups thing <thing_id> <user_token>
```

#### List Profiles by Group
```bash
mainfluxlabs-cli groups profiles <group_id> <user_token>
```

#### View Group by Profile
```bash
mainfluxlabs-cli groups profile <profile_id> <user_token>
```

#### Create Group Membership
```bash
mainfluxlabs-cli group_memberships create '[{"member_id":"<member_id>","email":"<email>","role":"<role>"}]' <group_id> <user_token>
```

#### Remove Group Membership
```bash
mainfluxlabs-cli group_memberships delete '["<member_id>"]' <group_id> <user_token>
```

#### Update Group Membership
```bash
mainfluxlabs-cli group_memberships update '[{"member_id":"<member_id>","role":"<new_role>"}]' <group_id> <user_token>
```

#### List Group Memberships
```bash
mainfluxlabs-cli group_memberships get <group_id> <user_token>
```

### Orgs
#### Create Org
```bash
mainfluxlabs-cli orgs create '{"name":"<org_name>","description":"<description>","metadata":{"key":"value",...}}' <user_token>
```

#### Get Org by ID
```bash
mainfluxlabs-cli orgs get <org_id> <user_token>
```

#### List all Orgs
```bash
mainfluxlabs-cli orgs get all <user_token>
```

#### Update Org
```bash
mainfluxlabs-cli orgs update '{"name":"<new_name>"}' <org_id> <user_token>
```

#### Delete Org
```bash
mainfluxlabs-cli orgs delete <org_id> <user_token>
```

#### Create Org Membership
```bash
mainfluxlabs-cli org_memberships create '[{"member_id":"<member_id>","email":"<email>","role":"<role>"}]' <org_id> <user_token>
```

#### Remove Org Membership
```bash
mainfluxlabs-cli org_memberships delete '["<member_id>"]' <org_id> <user_token>
```

#### Get Org Membership
```bash
mainfluxlabs-cli org_memberships get <all | member_id> <org_id> <user_token>
```

#### Update Org Membership
```bash
mainfluxlabs-cli org_memberships update '[{"member_id":"<member_id>","role":"<new_role>"}]' <org_id> <user_token>
```

#### List Org Membership
```bash
mainfluxlabs-cli org_memberships members <org_id> <user_token>
```

### Webhooks
#### Create Webhooks
```bash
mainfluxlabs-cli webhooks create '[{"name":"<webhook_name>","url":"<http://webhook-url.com>","headers":{"key":"value",...}}]' <thing_id> <user_token>
```

#### Get Webhook by ID
```bash
mainfluxlabs-cli webhooks get by-id <id> <user_token>
```

#### Get Webhooks by Group
```bash
mainfluxlabs-cli webhooks get by-group <group_id> <user_token>
```

#### Update Webhook
```bash
mainfluxlabs-cli webhooks update '{"name":"<new_name>","url":"<http://webhook-url.com>"}' <webhook_id> <user_token>
```

#### Delete Webhooks
```bash
mainfluxlabs-cli webhooks delete '["<webhook_id>"]' <user_token>
```

### Keys management
#### Issue a new Key
```bash
mainfluxlabs-cli keys issue <duration> <user_token>
```

#### Remove API key from database
```bash
mainfluxlabs-cli keys revoke <key_id> <user_token>
```

#### Retrieve API key with given id
```bash
mainfluxlabs-cli keys retrieve <key_id> <user_token>
```

### Benchmark
Provision orgs, groups, transformer profiles, things, rules, integrations, and files, then publish backfilled JSON messages over HTTP, MQTT, MQTT over WebSocket, and CoAP to load-test ingestion, storage, and rule processing.

#### Run a benchmark
```bash
mainfluxlabs-cli benchmark <username> <password>
```

#### Run against a remote deployment
```bash
mainfluxlabs-cli benchmark <username> <password> --url https://example.com
```

#### Run a full scenario with every integration
Start the simulator addons, then provision 30 things across 3 orgs and 6 groups, assign 3 rules to every thing, attach a downlink, Modbus clients and a webhook to every thing, upload 5 files per thing, and publish 10000 messages per thing at up to 5000 messages per second over every protocol. The simulator hostnames resolve only inside the Docker network of the deployment.
```bash
docker compose -f docker/addons/downlink-simulator/docker-compose.yml up -d
docker compose -f docker/addons/modbus-simulator/docker-compose.yml up -d

mainfluxlabs-cli benchmark <username> <password> \
  --orgs 3 --groups 2 --things 30 \
  --messages 300000 --rate 5000 \
  --rules 100 --rules-per-thing 3 --scripts 20 \
  --downlink-target http://downlink-simulator:8080 \
  --modbus-target modbus-simulator:5020-5049 \
  --webhook-target http://downlink-simulator:8080
```

#### Run a local demo
One org, 3 groups and 15 things with every feature. Start the simulator addons first.
```bash
mainfluxlabs-cli benchmark <username> <password> \
  --orgs 1 --groups 3 --things 15 --messages 30000 --rate 1000 \
  --rules 100 --rules-per-thing 3 --scripts 20 \
  --mqtt 25 --ws 25 --coap 25 --files 5 \
  --downlink-target http://downlink-simulator:8080 \
  --modbus-target modbus-simulator:5020-5049 \
  --webhook-target http://downlink-simulator:8080
```

#### Run a remote demo
Remote deployments cannot reach the simulators, and `--mtls` requires an HTTPS URL.
```bash
mainfluxlabs-cli benchmark <username> <password> --url https://example.com \
  --orgs 1 --groups 3 --things 15 --messages 30000 --rate 1000 \
  --rules 100 --rules-per-thing 3 --scripts 20 \
  --mqtt 25 --ws 25 --coap 25 --files 5 --mtls
```

#### Flags
| Flag                | Default | Description                                                                   |
| ------------------- | ------- | ----------------------------------------------------------------------------- |
| `--orgs`            | `3`     | Number of orgs to create                                                      |
| `--groups`          | `5`     | Number of groups per org                                                      |
| `--things`          | `100`   | Number of things to create                                                    |
| `--messages`        | `10000` | Number of messages to send                                                    |
| `--rate`            | `0`     | Approximate maximum messages per second, `0` disables the limit               |
| `--batch`           | `100`   | Maximum number of messages per request                                        |
| `--backfill-days`   | `30`    | Spread message timestamps over the last N days                                |
| `--mtls`            | `false` | Authenticate a random half of the things over mutual TLS                      |
| `--rules`           | `70`    | Percentage of things that are assigned rules with an alarm action             |
| `--rules-per-thing` | `1`     | Number of rules with distinct conditions that each selected thing is assigned |
| `--scripts`         | `10`    | Percentage of rules whose condition is a Lua script                           |
| `--mqtt`            | `25`    | Percentage of things that publish over MQTT instead of HTTP                   |
| `--mqtt-url`        | `""`    | MQTT broker URL, derived from the HTTP adapter URL when empty                 |
| `--ws`              | `25`    | Percentage of things that publish over MQTT over WebSocket instead of HTTP    |
| `--ws-url`          | `""`    | MQTT over WebSocket URL, derived from the HTTP adapter URL when empty         |
| `--coap`            | `25`    | Percentage of things that publish over CoAP instead of HTTP                   |
| `--coap-url`        | `""`    | CoAP adapter URL, derived from the HTTP adapter URL when empty                |
| `--downlink-target` | `""`    | URL that the downlinks service polls for each thing                           |
| `--modbus-target`   | `""`    | Modbus TCP `host:port` or `host:first-last` port range that the service polls |
| `--webhook-target`  | `""`    | URL that receives the messages of each thing                                  |
| `--files`           | `5`     | Number of small files of random formats that each thing uploads               |

Every group holds three profiles, one per purpose, and the things are assigned to the profiles in turn. Consecutive things take in turn the `sensor`, `gateway`, `device`, `controller` and `actuator` types.

| Profile purpose          | Message fields                                                                               |
| ------------------------ | -------------------------------------------------------------------------------------------- |
| `Environment Monitoring` | `temperature`, `humidity`, `pressure`, `co2`, `noise_db`, `pm2_5`                            |
| `Energy Metering`        | `temperature`, `voltage`, `current`, `power`, `energy_wh`, `vibration`, `uptime`, `relay_on` |
| `Smart City`             | `temperature`, `fill_level`, `vehicle_count`, `occupied`                                     |

Each message also carries the `battery`, `rssi` and `status` fields and the coordinates of its thing. Each thing stands at a landmark of the centre of Belgrade, and every fifth thing drives one lap of a closed street loop through the landmarks over the backfill window, from its own starting point. A driving thing reports its position without GPS noise in the messages at which it has advanced another 70 meters, so that its positions never overlap on a map. The things alternate between `lat` and `lon` fields, a `location` object with `latitude` and `longitude` fields, a `gps` object with `lat` and `lng` fields, and a `position` field holding a `"<latitude>,<longitude>"` string.

Consecutive profiles parse the timestamp in turn as Unix seconds, milliseconds and microseconds, RFC 3339 and ISO 8601, and take each message from the payload root, from a `data` object and from an `uplink.decoded` object through the transformer `data_field`. The wrapped messages carry a `port` field that the transformer discards. Each profile is named after its purpose.

Each request carries a random number of messages between 1 and `--batch`, sent as a JSON object for a single message and as a JSON array otherwise. The sustained ingestion rate is bounded by the database insert rate, so `--rate` should be set to that rate to prevent the message broker buffer from overflowing.

With `--mtls`, every thing that presents a certificate obtains one from the certs service with an ECDSA P-256 key valid for one year, and its name ends in `mtls` or in `-cert`. The selected things publish over HTTPS with their certificates instead of the `Authorization` header, so the deployment must verify client certificates and still accept the header from the remaining things. The MQTT and MQTT over WebSocket things then also present their certificates to the proxy, and the MQTT things authenticate with the internal key, which the proxy requires to equal the certificate common name.

With `--mqtt`, `--ws` and `--coap`, whose sum must not exceed 100, the given percentage of the things that do not use mutual TLS publish over the given protocol, and the remaining things publish over HTTP. The things take in turn no subtopic, the `telemetry` subtopic and a `telemetry/<number>` subtopic that holds the thing number. HTTP publishes to the `/messages/<subtopic>` path, and MQTT, MQTT over WebSocket and CoAP publish to the `things/<thing_id>/messages/<subtopic>` topic or path, without the subtopic segment when the thing has none.

Over MQTT and MQTT over WebSocket, each request is one QoS 1 message, authenticated with the `internal` or `external` username and the thing key as the password. The default broker URL uses port 1883 over TCP, or port 8883 over TLS when the HTTP adapter URL uses HTTPS, and the default WebSocket URL is the `/mqtt` path of the HTTP adapter host over `ws` or `wss`.

Over CoAP, each request is one confirmable POST request. The default CoAP URL uses port 5683 with the thing key in the `auth` and `type` queries, or port 5684 over DTLS when the HTTP adapter URL uses HTTPS, with the thing ID as the PSK identity and the pre-shared key derived from the internal thing key.

With `--rules`, the selected things are assigned `--rules-per-thing` rules with an alarm action, at most 3, out of `temperature > 30`, `battery < 10 AND rssi < -90` and `temperature > 33 OR battery < 5`. With `--scripts`, part of the rules of `Environment Monitoring` things use a Lua script condition on the `co2` field instead, at most one rule per thing. The profiles of every thing route messages to the rules service when `--rules` is greater than 0.

With `--downlink-target`, `--modbus-target` and `--webhook-target`, every thing is assigned a downlink that sends a GET request to the target every minute, Modbus clients that each minute read and write holding registers, covering every field type and byte order, and a webhook that forwards its messages to the target. The services resolve these targets, so they must be reachable from the deployment network. Each downlink polls its own path under the target, because the downlinks service limits the request rate per URL. Since the modbus service limits the request rate per port, the things are spread over the ports of a port range, and only six things per port receive Modbus clients, two per thing. The `downlink-simulator` and `modbus-simulator` addons in `docker/addons` serve these targets at `http://downlink-simulator:8080` and `modbus-simulator:5020-5049`, and the downlink simulator also accepts the webhook requests.

With `--files`, each thing uploads small files to the `/files` endpoint of the file store as a multipart form authenticated with its thing key. Each thing picks distinct random formats out of CSV, TXT, PDF, PNG, SVG, BIN, Intel HEX, ZIP, IFC and E57, each a minimal valid file of its format, and names after the tenth file carry a round number, such as `readings-2.csv`.

The results report the rules per condition type, the requests and messages per protocol, and the failed requests per cause.
