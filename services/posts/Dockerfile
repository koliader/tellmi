# Build stage
FROM golang:1.26.5-alpine3.24 AS builder
WORKDIR /src/services/posts

# Copy the sdk first (go.mod's replace points at ../../pkg)
COPY pkg /src/pkg

# Copy go.mod/go.sum first for caching, then download
COPY services/posts/go.mod services/posts/go.sum ./
RUN go mod download

# Now copy the rest of the app source
COPY services/posts/. .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main cmd/main.go

RUN apk add --no-cache curl
RUN curl -L https://github.com/golang-migrate/migrate/releases/download/v4.17.0/migrate.linux-amd64.tar.gz | tar -xzv
RUN mv migrate /usr/local/bin/migrate

# Run stage
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /src/services/posts/main .
COPY --from=builder /usr/local/bin/migrate /usr/local/bin/migrate
COPY --from=builder /src/services/posts/internal/store/db/migration ./migration
USER appuser
ENV ENVIRONMENT=docker
EXPOSE 8082
CMD ["/app/main"]
