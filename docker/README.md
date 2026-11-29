# Docker Composition

Configure environment variables and run Mainflux Docker Composition.

*Note**: `docker-compose` uses `.env` file to set all environment variables. Ensure that you run the command from the same location as .env file.

## Installation

Follow the [official documentation](https://docs.docker.com/compose/install/).


## Usage

Run following commands from project root directory.

```
docker-compose -f docker/docker-compose.yml up
```

```
docker-compose -f docker/addons/<path>/docker-compose.yml  up
```

To pull docker images from a specific release you need to change the value of `MF_RELEASE_TAG` in `.env` before running these commands.

### Filestore volume ownership

The filestore service runs as the non-root user with UID 65532. Docker assigns this ownership only to a newly created volume, so a filestore volume that an earlier release created remains owned by root and rejects uploads. Change its ownership once before the upgraded filestore service starts:

```
docker run --rm -v docker_mainfluxlabs-filestore-volume:/files busybox chown -R 65532:65532 /files
```

The `docker_` prefix is the Compose project name, which `docker volume ls` shows.
