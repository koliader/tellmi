# Build stage
FROM golang:1.26.5-alpine3.24 AS builder
WORKDIR /src/services/gateway
COPY pkg /src/pkg
COPY services/gateway/go.mod services/gateway/go.sum ./
RUN go mod download
COPY services/gateway/. .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main cmd/main.go

# Run stage
FROM alpine:3.21
RUN apk add --no-cache ca-certificates
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /src/services/gateway/main .
USER appuser
ENV ENVIRONMENT=docker
EXPOSE 8080
CMD ["/app/main"]
