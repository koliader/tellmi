# Local stack

`make run` starts everything defined in `deploy/local/compose.yaml`: Postgres,
RabbitMQ, Redis, the migrations, users, posts, gateway, the web client and (unless
`OBSERVABILITY=0`) Tempo, Loki, Prometheus and the OpenTelemetry collector.
`make stop` removes the containers and keeps the data; `make reset` also deletes the
volumes. `make ps` and `make logs [SERVICE=users]` show what is running.

| What        | Address |
|-------------|---------|
| web client  | http://localhost:3000 |
| API         | http://localhost:8080 |
| Postgres    | localhost:5434 (root/secret), databases `tellmi_users`, `tellmi_posts` |
| RabbitMQ    | localhost:5672, UI http://localhost:15672 (guest/guest) |
| Redis       | localhost:6379 |
| Prometheus  | http://localhost:9091 |
| Tempo / Loki | http://localhost:3200 / http://localhost:3100 |
| OTLP        | localhost:4317 (gRPC), 4318 (HTTP) |

Grafana is not part of the stack; point a datasource at the three URLs above if you
want the UI.

This replaced `deploy/local/run-local.sh` (plain `docker run` per container). The
reasoning that script carried in its comments is kept here.

## One Postgres, two databases

`tellmi_users` and `tellmi_posts` are separate databases in one instance, not two
instances. They stay separate logically (migrations never cross between them and the
users service cannot query posts) but share a port, a healthcheck and one container
to wait for. A second instance bought isolation that PostgreSQL already gives per
database, at the cost of another ~400 MB of RAM and another thing that can fail to
start. Kubernetes (`deploy/k8s`) does run two instances: a StatefulSet per database
is the conventional shape there, and running the services independently is the point.

`POSTGRES_DB` creates only `tellmi_users`; `deploy/local/init-databases.sh` creates
`tellmi_posts`. It runs once, on an empty volume.

The host port is 5434, not 5432, so the stack can run next to another Postgres on the
default port.

## Migrations

`migrate-users` and `migrate-posts` are one-shot containers that run the same
`migrate` binary and migration files as the Kubernetes initContainers, from the
service's own image, so the schema is defined once. The services start only after
their migration exits successfully. `migrate up` is a no-op when the schema is
current, so every `make run` is safe.

## Names on the network

The services address each other by bare names (`users:8081`, `posts:8082`), which
are the compose service names. The gateway also answers to `gateway-service`: the
client image has the gateway address compiled in, and the name it compiled is the
Kubernetes Service name. The alias lets the same client image work in both setups.
Without it every API call through the client fails with a slow 500 rather than a DNS
error.

The earlier script used a Docker network named `tellmi-local`, not `tellmi`, because
minikube creates a network named after its profile and the profile is called
`tellmi`. Compose names its network `tellmi_default`, which does not collide either.

## Telemetry switch

Telemetry is controlled by `OTEL_SDK_DISABLED` (see `pkg/otel/otel.go`): an explicit
`true` installs no exporters at all, so nothing waits on a collector. Before that
switch existed, the exporter endpoint defaulted to `localhost:4317`, the exporter
blocked on connect, and every request through the gateway returned 500 after the 30 s
export timeout: a missing observability stack took the API offline. `make run` sets
`OTEL_SDK_DISABLED=false` and starts the `observability` profile;
`OBSERVABILITY=0 make run` sets it to `true` and starts neither.

Metrics do not depend on the collector: each service serves `/metrics` on its health
port (8084 users, 8085 posts, 8086 gateway) from an in-process Prometheus exporter.

## Data volume

The Postgres data lives in the volume `tellmi-pg16`, at the volume root with the
default `PGDATA`. A `PGDATA` override once pointed at a subdirectory while the real
cluster sat at the root; initdb silently created a fresh empty cluster next to the old
data and the service came up with none of its rows and no error. Do not set `PGDATA`
for this volume.

Миграции, индексы и политика ключей Redis описаны в [data.md](data.md).
