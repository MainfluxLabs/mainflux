# Copyright (c) Mainflux
# SPDX-License-Identifier: Apache-2.0

MF_DOCKER_IMAGE_NAME_PREFIX ?= mainfluxlabs
BUILD_DIR = build
SERVICES = users things http coap ws postgres-writer postgres-reader timescale-writer timescale-reader cli \
	auth mqtt certs smtp-notifier smpp-notifier alarms rules filestore downlinks modbus \
	uiconfigs converters webhooks audit shadows ota pyscripts kafka-forwarder

GENERIC_SERVICES = $(filter-out pyscripts,$(SERVICES))
DOCKERS = $(addprefix docker_,$(GENERIC_SERVICES))
DOCKERS_DEV = $(addprefix docker_dev_,$(GENERIC_SERVICES))
CGO_ENABLED ?= 0
GOOS ?= linux
GOARCH ?= $(shell go env GOARCH)
VERSION ?= $(shell git describe --abbrev=0 --tags)
COMMIT ?= $(shell git rev-parse HEAD)
TIME ?= $(shell date +%F_%T)

ifneq ($(MF_BROKER_TYPE),)
    MF_BROKER_TYPE := $(MF_BROKER_TYPE)
else
    MF_BROKER_TYPE=nats
endif

define compile_service
	CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS) GOARCH=$(GOARCH) GOARM=$(GOARM) \
	go build -mod=vendor -tags $(MF_BROKER_TYPE) -ldflags "-s -w \
	-X 'github.com/MainfluxLabs/mainflux.BuildTime=$(TIME)' \
	-X 'github.com/MainfluxLabs/mainflux.Version=$(VERSION)' \
	-X 'github.com/MainfluxLabs/mainflux.Commit=$(COMMIT)'" \
	-o ${BUILD_DIR}/mainfluxlabs-$(1) cmd/$(1)/main.go
endef

define make_docker_python
	docker build \
		--no-cache \
		--build-arg SVC=pyscripts \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg TIME=$(TIME) \
		--tag=$(MF_DOCKER_IMAGE_NAME_PREFIX)/pyscripts:$(VERSION) \
		--output type=docker \
		-f docker/Dockerfile.python .
endef

define make_docker
	$(eval svc=$(subst docker_,,$(1)))

	docker build \
		--no-cache \
		--build-arg SVC=$(svc) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg TIME=$(TIME) \
		--tag=$(MF_DOCKER_IMAGE_NAME_PREFIX)/$(svc):$(VERSION) \
		--output type=docker \
		-f docker/Dockerfile .
endef

define make_docker_dev
	$(eval svc=$(subst docker_dev_,,$(1)))

	docker build \
		--no-cache \
		--build-arg SVC=$(svc) \
		--tag=$(MF_DOCKER_IMAGE_NAME_PREFIX)/$(svc):$(VERSION) \
		-f docker/Dockerfile.dev ./build
endef

all: $(SERVICES)

.PHONY: all $(SERVICES) dockers dockers_dev docker_pyscripts $(DOCKERS_PUSH) latest release logs_%

clean:
	rm -rf ${BUILD_DIR}

cleandocker:
	# Stops containers and removes containers, networks, volumes, and images created by up
	docker-compose -f docker/docker-compose.yml down --rmi all -v --remove-orphans

ifdef pv
	# Remove unused volumes
	docker volume ls -f name=$(MF_DOCKER_IMAGE_NAME_PREFIX) -f dangling=true -q | xargs -r docker volume rm
endif

install:
	cp ${BUILD_DIR}/* $(GOBIN)

test:
	go test -mod=vendor -v -race -count 1 -tags test $(shell go list ./... | grep -v 'vendor\|cmd')

proto:
	protoc --gofast_out=plugins=grpc:. pkg/proto/*.proto

$(SERVICES):
	$(call compile_service,$(@))

$(DOCKERS):
	$(call make_docker,$(@),$(GOARCH))

docker_pyscripts:
	$(call make_docker_python)

$(DOCKERS_DEV):
	$(call make_docker_dev,$(@))

dockers: $(DOCKERS) docker_pyscripts
dockers_dev: $(DOCKERS_DEV)

define docker_push
	for svc in $(SERVICES); do \
		docker push $(MF_DOCKER_IMAGE_NAME_PREFIX)/$$svc:$(1); \
	done
endef

changelog:
	git log $(shell git describe --tags --abbrev=0)..HEAD --pretty=format:"- %s"

latest: dockers
	for svc in $(SERVICES); do \
		docker tag $(MF_DOCKER_IMAGE_NAME_PREFIX)/$$svc:$(VERSION) $(MF_DOCKER_IMAGE_NAME_PREFIX)/$$svc:latest; \
	done
	$(call docker_push,$(VERSION))

define make_docker_push
	$(eval svc=$(subst docker_,,$(subst _push,,$(1))))
	docker buildx build --platform="linux/amd64,linux/arm64" \
		--no-cache \
		--sbom=true \
		--provenance=mode=max \
		--build-arg SVC=$(svc) \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg TIME=$(TIME) \
		--tag=$(MF_DOCKER_IMAGE_NAME_PREFIX)/$(svc):$(VERSION) \
		-f $(if $(filter pyscripts,$(svc)),docker/Dockerfile.python,docker/Dockerfile) . --push
endef

DOCKERS_PUSH = $(addsuffix _push,$(DOCKERS) docker_pyscripts)

$(DOCKERS_PUSH):
	$(call make_docker_push,$(@))

release:
	for svc in $(SERVICES); do \
		dockerfile=docker/Dockerfile; \
		if [ "$$svc" = "pyscripts" ]; then dockerfile=docker/Dockerfile.python; fi; \
		docker buildx build --platform=linux/amd64,linux/arm64 \
			--no-cache \
			--sbom=true \
			--provenance=mode=max \
			--build-arg SVC=$$svc \
			--build-arg VERSION=$(VERSION) \
			--build-arg COMMIT=$(COMMIT) \
			--build-arg TIME=$(TIME) \
			--tag=$(MF_DOCKER_IMAGE_NAME_PREFIX)/$$svc:$(VERSION) \
			-f $$dockerfile . --push; \
	done

rundev:
	cd scripts && ./run.sh

run:
	docker compose -f docker/docker-compose.yml up -d

down:
	docker compose -f docker/docker-compose.yml down

logs:
	docker compose -f docker/docker-compose.yml logs -f

logs_%:
	docker compose -f docker/docker-compose.yml logs -f $*
