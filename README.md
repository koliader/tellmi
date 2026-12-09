# tellmi

[![CI](https://github.com/koliader/tellmi/actions/workflows/ci.yml/badge.svg)](https://github.com/koliader/tellmi/actions/workflows/ci.yml)

A small blogging platform built as a set of Go microservices with a Next.js client.
Users register, write posts in categories, comment, and manage their profile;
admins moderate users, posts and categories.

## Architecture

```mermaid
flowchart LR
    web[Next.js client] -->|REST + JWT| gw[gateway]
    gw -->|gRPC| users[users service]
    gw -->|gRPC| posts[posts service]
    users --> pgu[(Postgres: tellmi_users)]
    posts --> pgp[(Postgres: tellmi_posts)]
    posts --> redis[(Redis: feed cache)]
    users -->|outbox → events| mq[[RabbitMQ]]
    mq --> posts
```

- **gateway**: the only public entry point. REST API on Gin, JWT auth with refresh tokens, calls the services over gRPC.
- **users**: accounts, profiles, avatars, roles. Changes are written to an outbox table in the same transaction and published to RabbitMQ.
- **posts**: posts, categories and comments. Consumes user events, caches the feed in Redis.
- Each service owns its database; nothing queries another service's tables.

## Stack

Go, Gin, gRPC / Protocol Buffers, PostgreSQL, sqlc, RabbitMQ, Redis, Next.js 16 / React 19,
Docker Compose, Kubernetes manifests, OpenTelemetry (Tempo, Loki, Prometheus),
GitHub Actions, Playwright, k6.

## Run it

Requires Docker.

```bash
make env   # create local config from the *.example templates
make run   # build and start the whole stack
```

| What | Address |
|---|---|
| Web client | http://localhost:3000 |
| API | http://localhost:8080 |
| RabbitMQ UI | http://localhost:15672 |
| Prometheus | http://localhost:9091 |

`make stop` stops the stack and keeps the data, `make reset` also deletes it,
`make logs SERVICE=users` follows one service. Details: [docs/local-stack.md](docs/local-stack.md).

## Tests and quality

- `make test`: Go unit and integration tests with the race detector (integration tests use a migrated test database, `make test-db`).
- `tests/e2e`: API end-to-end tests against the running stack (auth, admin, HTTP contract, feed cache).
- `web/tests`: Playwright smoke test of the client.
- `tests/loadtest`: k6 load scenarios.
- `make lint`: golangci-lint and ESLint.

CI runs lint, the web build, race tests and the end-to-end suite against the full stack on every push to `main`.

## Layout

```
services/   gateway, users, posts
pkg/        shared code: config, errors, middleware, OpenTelemetry, RabbitMQ, tokens
proto/      gRPC definitions
web/        Next.js client
tests/      e2e and load tests
deploy/     local compose stack, Kubernetes, observability
docs/       notes on the data model and the local stack
```

## License

[MIT](LICENSE)
