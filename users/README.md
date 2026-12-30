# Users Service

The Users service manages user accounts, authentication, and platform-level access control. It provides multiple registration flows, JWT-based token issuance, OAuth integration, and a platform invite system for onboarding new users into organizations and groups.

## Configuration

The service is configured using the environment variables presented in the following table. Note that any unset variables will be replaced with their default values.

| Variable                           | Description                                                                | Default                  |
| ---------------------------------- | -------------------------------------------------------------------------- | ------------------------ |
| `MF_USERS_LOG_LEVEL`               | Log level for Users (debug, info, warn, error)                             | error                    |
| `MF_USERS_DB_HOST`                 | Database host address                                                      | localhost                |
| `MF_USERS_DB_PORT`                 | Database host port                                                         | 5432                     |
| `MF_USERS_DB_USER`                 | Database user                                                              | mainflux                 |
| `MF_USERS_DB_PASS`                 | Database password                                                          | mainflux                 |
| `MF_USERS_DB`                      | Name of the database used by the service                                   | users                    |
| `MF_USERS_DB_SSL_MODE`             | Database connection SSL mode (disable, require, verify-ca, verify-full)    | disable                  |
| `MF_USERS_DB_SSL_CERT`             | Path to the PEM encoded certificate file                                   |                          |
| `MF_USERS_DB_SSL_KEY`              | Path to the PEM encoded key file                                           |                          |
| `MF_USERS_DB_SSL_ROOT_CERT`        | Path to the PEM encoded root certificate file                              |                          |
| `MF_USERS_HTTP_PORT`               | Users service HTTP port                                                    | 8180                     |
| `MF_USERS_METRICS_PORT`            | Metrics HTTP port                                                          | 9302                     |
| `MF_USERS_GRPC_PORT`               | Users service gRPC port (used by Auth service)                             | 8184                     |
| `MF_USERS_SERVER_CERT`             | Path to server certificate in PEM format                                   |                          |
| `MF_USERS_SERVER_KEY`              | Path to server key in PEM format                                           |                          |
| `MF_USERS_PLATFORM_OWNER_EMAIL`    | Default platform owner user email, created on startup                      |                          |
| `MF_USERS_PLATFORM_OWNER_PASSWORD` | Default platform owner user password, created on startup                   |                          |
| `MF_USERS_PASS_MIN_LENGTH`         | Minimum password length in characters, between 8 and 128                   | 15                       |
| `MF_USERS_LOGIN_MAX_ATTEMPTS`      | Maximum failed login attempts allowed per account within the window        | 5                        |
| `MF_USERS_LOGIN_ATTEMPTS_WINDOW`   | Fixed window duration for counting failed login attempts                   | 15m                      |
| `MF_USERS_SELF_REGISTER_ENABLED`   | Allow users to self-register. If false, only admins can create accounts    | true                     |
| `MF_AUTH_GRPC_URL`                 | Auth service gRPC URL                                                      | localhost:8181           |
| `MF_AUTH_GRPC_TIMEOUT`             | Auth service gRPC request timeout                                          | 1s                       |
| `MF_AUTH_CLIENT_TLS`               | Enable TLS for Auth gRPC connection                                        | false                    |
| `MF_AUTH_CA_CERTS`                 | Path to trusted CAs in PEM format for Auth gRPC TLS                        |                          |
| `MF_JAEGER_URL`                    | Jaeger server URL for distributed tracing. Leave empty to disable tracing. |                          |
| `MF_EMAIL_HOST`                    | Mail server host                                                           | localhost                |
| `MF_EMAIL_PORT`                    | Mail server port                                                           | 25                       |
| `MF_EMAIL_USERNAME`                | Mail server username                                                       |                          |
| `MF_EMAIL_PASSWORD`                | Mail server password                                                       |                          |
| `MF_EMAIL_FROM_ADDRESS`            | Email "from" address                                                       |                          |
| `MF_EMAIL_FROM_NAME`               | Email "from" name                                                          |                          |
| `MF_EMAIL_TEMPLATES_DIR`           | Path to the directory containing email templates                           | `.`                      |
| `MF_HOST`                          | Frontend URL base included in user-facing emails                           | http://localhost         |
| `MF_REQUIRE_EMAIL_VERIFICATION`    | Whether email verification is required during self-registration            | false                    |
| `MF_INVITE_DURATION`               | Validity duration of created Platform Invites                              | 168h                     |
| `MF_REDIRECT_LOGIN_URL`            | Path appended to `MF_HOST` for post-OAuth login redirects                  |                          |
| `MF_USERS_ES_URL`                  | Event store (Redis) URL                                                    | redis://localhost:6379/0 |
| `MF_USERS_ES_STREAM_MAXLEN`        | Approximate maximum number of entries kept in the event stream             | 100000                   |
| `MF_USERS_ES_BUFFER_SIZE`          | Capacity of the in-memory buffer for events awaiting publishing            | 10000                    |
| `MF_GOOGLE_CLIENT_ID`              | Google OAuth application client ID                                         |                          |
| `MF_GOOGLE_CLIENT_SECRET`          | Google OAuth application client secret                                     |                          |
| `MF_GOOGLE_REDIRECT_URL`           | Google OAuth callback path (appended to `MF_HOST`)                         |                          |
| `MF_GOOGLE_USER_INFO`              | Google API endpoint for fetching user profile                              |                          |
| `MF_GITHUB_CLIENT_ID`              | GitHub OAuth application client ID                                         |                          |
| `MF_GITHUB_CLIENT_SECRET`          | GitHub OAuth application client secret                                     |                          |
| `MF_GITHUB_REDIRECT_URL`           | GitHub OAuth callback path (appended to `MF_HOST`)                         |                          |
| `MF_GITHUB_USER_INFO`              | GitHub API endpoint for fetching user profile                              |                          |
| `MF_GITHUB_USER_EMAILS`            | GitHub API endpoint for fetching user email addresses                      |                          |
| `MF_OIDC_ISSUER_URL`               | OIDC issuer URL used for discovery; empty disables the `oidc` provider     |                          |
| `MF_OIDC_CLIENT_ID`                | OIDC client ID                                                             |                          |
| `MF_OIDC_CLIENT_SECRET`            | OIDC client secret                                                         |                          |
| `MF_OIDC_REDIRECT_URL`             | OIDC callback path (appended to `MF_HOST`)                                 |                          |

> **Note:** If `MF_EMAIL_TEMPLATES_DIR` does not point to a valid directory containing the required templates, the service will start normally but email-based features (email verification, platform invites) will not work.

## Password policy

Passwords are checked on registration, self-registration, platform invite registration, password change and password reset. Login does not apply the policy, so existing passwords keep working.

- The password is normalized to Unicode NFKC before validation and hashing.
- Length is at least `MF_USERS_PASS_MIN_LENGTH` and at most 128 characters, counted in Unicode code points.
- All characters are allowed, including spaces, symbols and Unicode. There are no uppercase, digit or special character requirements.
- The password must not be on the [NCSC list of the 100,000 most used passwords](https://github.com/danielmiessler/SecLists/blob/master/Passwords/Common-Credentials/100k-most-used-passwords-NCSC.txt), compared case-insensitively.
- The password must not contain the local part of the user's e-mail address, compared case-insensitively, when the local part has at least 3 characters.

`MF_USERS_PLATFORM_OWNER_PASSWORD` must meet the policy, otherwise the service fails to start.

Passwords are hashed with Argon2id (19 MiB of memory, 2 iterations, parallelism 1) and stored in PHC string format. Passwords hashed with bcrypt by earlier versions keep working: on the next successful login, the bcrypt hash is replaced with an Argon2id hash.

## Failed-login rate limiting

Failed logins for existing enabled accounts are tracked in PostgreSQL over `MF_USERS_LOGIN_ATTEMPTS_WINDOW` (`MF_USERS_LOGIN_MAX_ATTEMPTS` attempts per window). Exceeding the limit returns HTTP `429 Too Many Requests` with a `Retry-After` header. The counter resets on successful login, password update, or window expiration.

## Deployment

The service itself is distributed as Docker container. Check the [`users`](https://github.com/MainfluxLabs/mainflux/blob/master/docker/docker-compose.yml) service section in docker-compose to see how service is deployed.

To start the service, execute the following shell script:

```bash
# Download the latest version of the service
git clone https://github.com/MainfluxLabs/mainflux

cd mainflux

# compile the users service
make users

# Copy binary to bin
make install

# Set the environment variables and run the service
MF_USERS_LOG_LEVEL=[Users log level] \
MF_USERS_DB_HOST=[Database host address] \
MF_USERS_DB_PORT=[Database host port] \
MF_USERS_DB_USER=[Database user] \
MF_USERS_DB_PASS=[Database password] \
MF_USERS_DB=[Name of the database used by the service] \
MF_USERS_HTTP_PORT=[Service HTTP port] \
MF_USERS_METRICS_PORT=[Metrics HTTP port] \
MF_JAEGER_URL=[Jaeger server URL] \
MF_EMAIL_HOST=[Mail server host] \
MF_EMAIL_PORT=[Mail server port] \
MF_EMAIL_USERNAME=[Mail server username] \
MF_EMAIL_PASSWORD=[Mail server password] \
MF_EMAIL_FROM_ADDRESS=[Email from address] \
MF_EMAIL_FROM_NAME=[Email from name] \
$GOBIN/mainfluxlabs-users
```

## Usage

For the full HTTP API reference, see the [OpenAPI specification](https://mainfluxlabs.github.io/docs/swagger/).
