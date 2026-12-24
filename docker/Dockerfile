FROM golang:1.27-alpine AS builder
ARG SVC
ARG VERSION
ARG COMMIT
ARG TIME

WORKDIR /go/src/github.com/MainfluxLabs/mainflux
COPY . .
RUN apk update \
    && apk add make\
    && make $SVC \
    && mv build/mainfluxlabs-$SVC /exe \
    && mkdir -p /etc/ssl/certs/crl /files

# scratch has no user concept; distroless/static provides a non-root user required by security policy.
FROM gcr.io/distroless/static:nonroot
COPY --from=builder /exe /
COPY --from=builder --chown=65532:65532 /etc/ssl/certs/crl /etc/ssl/certs/crl
COPY --from=builder --chown=65532:65532 /files /files
USER nonroot
ENTRYPOINT ["/exe"]
