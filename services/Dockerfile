# One image definition for every Go service. Build from the repository root:
#
#   docker build -f services/Dockerfile --build-arg SERVICE=gateway --target service .
#   docker build -f services/Dockerfile --build-arg SERVICE=users .
#   docker build -f services/Dockerfile --build-arg SERVICE=posts .
#
# The default target adds the migrate binary and the service's migrations, which
# users and posts run before they start (initContainer in k8s, a one-shot
# container locally). The gateway has no database and uses --target service.

ARG GO_IMAGE=golang:1.26.5-alpine3.24
ARG RUNTIME_IMAGE=alpine:3.21

FROM ${GO_IMAGE} AS builder
ARG SERVICE
RUN test -n "$SERVICE" || (echo "build with --build-arg SERVICE=<gateway|users|posts>" && false)
WORKDIR /src/services/${SERVICE}
# go.mod's replace points at ../../pkg, so the builder mirrors the repo layout.
COPY pkg /src/pkg
COPY services/${SERVICE}/go.mod services/${SERVICE}/go.sum ./
RUN go mod download
COPY services/${SERVICE}/. .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/main ./cmd \
 && mkdir -p /out/migration \
 && if [ -d internal/store/db/migration ]; then cp -r internal/store/db/migration/. /out/migration/; fi

FROM ${GO_IMAGE} AS migrate
RUN apk add --no-cache curl \
 && curl -fsSL https://github.com/golang-migrate/migrate/releases/download/v4.17.0/migrate.linux-amd64.tar.gz \
    | tar -xz -C /usr/local/bin migrate

FROM ${RUNTIME_IMAGE} AS service
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /out/main ./main
USER appuser
ENV ENVIRONMENT=docker
CMD ["/app/main"]

FROM service AS service-with-migrations
COPY --from=migrate /usr/local/bin/migrate /usr/local/bin/migrate
COPY --from=builder /out/migration ./migration
