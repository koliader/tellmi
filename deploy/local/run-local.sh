#!/usr/bin/env bash
#
# Runs the whole Tellmi stack in plain Docker -- no compose, no Kubernetes.
#
#   ./run-local.sh            start everything
#   ./run-local.sh status     what is up
#   ./run-local.sh logs [c]   follow logs (all containers, or one by name)
#   ./run-local.sh stop       stop and remove containers, KEEP the data
#   ./run-local.sh reset      stop, remove containers AND delete the databases
#
# Every service is a bare `docker run` on one user-defined bridge network, so each
# resolves the next by container name. That is the whole point of not using host
# networking: the service config points at `users-postgres`-style names rather than
# localhost, which means this stack cannot collide with anything else listening on
# the machine and the Go services need no changes to talk to each other.
#
# ONE Postgres, not two. tellmi_users and tellmi_posts are separate *databases* in a
# single instance rather than separate instances. They stay separate logically --
# migrations never cross between them and the users service cannot query posts --
# but they share a port, a healthcheck and one container to wait for. A second
# instance bought isolation that PostgreSQL already provides per-database, at the
# cost of another 400MB of RAM and another thing that can fail to start.
#
# For the Kubernetes equivalent see deploy/k8s/apply-all.sh, which does run two instances,
# because there a StatefulSet per database is the more conventional shape and the
# separation is the point of running the two services independently.
set -euo pipefail

# Resolved so mounted config can be addressed absolutely; runnable from any directory.
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

# NOT "tellmi". minikube creates a Docker network named after the profile, so a
# profile called "tellmi" already owns that name -- and an earlier version of this
# script used it, then deleted it on stop. minikube's container stores the network
# by ID, so removing and recreating a network with the same name is not enough:
# docker still looks for the original ID and start fails with
# "failed to set up container networking: network <id> not found".
#
# The suffix makes this stack's network unambiguously its own.
NETWORK="tellmi-local"

# Deliberately the same name the Kubernetes Service uses. The client image has
# GATEWAY_ORIGIN compiled into .next/routes-manifest.json at build time -- it is not
# a runtime variable -- so the only way one image serves both topologies is for the
# gateway to answer to that name here too. Without the alias the client 502s on
# every /api call, because "gateway-service" does not resolve in a plain Docker
# network.
GATEWAY_ALIAS="gateway-service"

# Host port for the shared database. 5432 is deliberately not used: the development
# databases this consolidates were already on 5432 from the earlier manual setup,
# and leaving that free means this stack and anything else can coexist.
PG_PORT="5434"
PROM_PORT="9091"

# RabbitMQ and Redis are NOT started by this script.
#
# These are hand-started containers named `rbm` and `redis`, and they are shared with
# anything else on the machine, so this script attaches to them rather than owning
# them. Running its own copy on a shifted port meant two of each and no way to tell
# from the app which one it was talking to.
#
# The names below are their real container names. Docker resolves those only if they
# are attached to this stack's network, which adopt_shared does.
EXTERNAL_RABBIT="rbm"
EXTERNAL_REDIS="redis"
RBM_URL="amqp://guest:guest@${EXTERNAL_RABBIT}:5672/"
REDIS_URL="${EXTERNAL_REDIS}:6379"

TOKEN_KEY="LLSzBzgxrL4iJ+pbsHHMCGQif1VwPe/FMD3ZWMLg4K4="

USERS_IMG="koliader/tellmi-users:v0.1.3"
POSTS_IMG="koliader/tellmi-posts:v0.1.4"
GATEWAY_IMG="koliader/tellmi-gateway:v0.1.3"
CLIENT_IMG="koliader/tellmi-client:v0.1.0"

PG_VOL="tellmi-pg16"
PROM_VOL="tellmi-prometheus"
TEMPO_VOL="tellmi-tempo"
LOKI_VOL="tellmi-loki"

# Written out once and used in three places -- the migration, the service's
# DB_SOURCE, and the printed hints. Defining them inline at each use site is how the
# migration and the service end up disagreeing about which database they are talking
# to, and that failure is silent until a query returns no rows.
USERS_DSN="postgresql://root:secret@pg16:5432/tellmi_users?sslmode=disable"
POSTS_DSN="postgresql://root:secret@pg16:5432/tellmi_posts?sslmode=disable"

# Telemetry is off by default here, and the whole observability stack with it.
#
# The SDK decides its mode from the environment (pkg/otel/otel.go): with
# OTEL_SDK_DISABLED set it installs no exporters at all, so there is no collector to
# reach and nothing to wait for. Before that switch existed the endpoint defaulted to
# localhost:4317, the exporter blocked on connect, and every request through the
# gateway returned 500 after the 30s export timeout -- a missing observability stack
# took the API offline.
#
# Metrics are unaffected in either mode: /metrics is served from an in-process
# Prometheus exporter and needs no collector, so it answers on :9464 whether or not
# anything scrapes it.
#
# To turn telemetry on, run with OBSERVABILITY=1. That starts the collector and
# points the services at it, and is the only difference -- no other env changes.
OTEL_ENV=(-e OTEL_SDK_DISABLED=true)
OBSERVABILITY_ENV=()
if [ "${OBSERVABILITY:-0}" = "1" ]; then
  OTEL_ENV=(
    -e OTEL_EXPORTER_OTLP_ENDPOINT="tellmi-otel-collector:4317"
    -e OTEL_EXPORTER_OTLP_INSECURE=true
  )
  OBSERVABILITY_ENV=(otel)
fi

# Explicit names, because the database is pg16 while the rest are tellmi-<service>;
# deriving names from a list gets one of them wrong.
# Deliberately excludes the shared rbm and redis: they are listed in stop/reset only
# so a leftover from the previous setup gets cleaned up, never as containers this
# script owns.
CONTAINERS=(
  pg16
  tellmi-rabbitmq
  tellmi-redis
  tellmi-prometheus
  tellmi-tempo
  tellmi-loki
  tellmi-otel-collector
  tellmi-users
  tellmi-posts
  tellmi-gateway
  tellmi-client
)

die() { echo "error: $*" >&2; exit 1; }
step() { echo; echo "==> $*"; }
have() { command -v "$1" >/dev/null 2>&1; }

# Guards every destructive action. The bare "pg16" predates this script and is
# adopted rather than matched by prefix, so it is listed explicitly.
is_ours() {
  case "$1" in
    pg16) return 0 ;;
  esac
  docker inspect -f '{{.Name}}' "$1" 2>/dev/null | grep -q '^/tellmi-'
}

# Attaches a container this script does not own to the stack's network.
#
# The attach is what makes the name resolvable: Docker's embedded DNS only answers
# for containers on the same network, and `rbm`/`redis` start on the default bridge
# network. Attaching a second network is non-destructive -- the container keeps
# serving its published ports on bridge exactly as before -- and it survives this
# script's stop, so the next start finds it already attached.
#
# Named "adopt" rather than "start" because the ownership is the whole point: this
# must never stop or remove them.
adopt_shared() {
  local what="$1" name="$2"
  if ! docker inspect "$name" >/dev/null 2>&1; then
    die "$name is not running; this script uses your existing $what container.
     Start it yourself, e.g.:  docker run -d --name $name <image>"
  fi

  if docker inspect -f '{{range $n, $_ := .NetworkSettings.Networks}}{{$n}} {{end}}' "$name" \
       | grep -qw "$NETWORK"; then
    echo "  $name already on $NETWORK"
    return
  fi

  docker network connect "$NETWORK" "$name" >/dev/null 2>&1 \
    && echo "  attached $name to $NETWORK" \
    || die "could not attach $name to $NETWORK"
}

need_image() {
  docker image inspect "$1" >/dev/null 2>&1 || die "missing image $1 -- build it first, see deploy/k8s/apply-all.sh"
}

# --- infra ------------------------------------------------------------------

start_infra() {
  have docker || die "docker is not on PATH"

  step "Network"
  if docker network inspect "$NETWORK" >/dev/null 2>&1; then
    echo "  network $NETWORK already exists"
  else
    docker network create "$NETWORK" >/dev/null
    echo "  created network $NETWORK"
  fi

  # A healthcheck is what makes the rest of this reliable. Without one, "started"
  # only means the container exists, and a migration running a second later fails
  # against a Postgres still in its own startup.
  step "Database (one instance, two databases)"
  if is_ours pg16 && [ "$(docker inspect -f '{{.State.Running}}' pg16 2>/dev/null)" = "true" ]; then
    echo "  pg16 already running"
  else
    docker rm -f pg16 >/dev/null 2>&1 || true
    # Refuses to start rather than silently reinitialising.
    #
    # The postgres image runs initdb when PGDATA looks empty, and it does not warn.
    # A PGDATA override pointed at a subdirectory while the real cluster sat at the
    # volume root, so initdb created a fresh empty cluster alongside the old data
    # and the service came up with none of its rows and no error. Checking for a
    # cluster at the volume root and refusing is the only safe response to a volume
    # that already holds one.
    if docker run --rm -v "$PG_VOL:/v" --entrypoint sh alpine -c \
         '[ -f /v/PG_VERSION ]' >/dev/null 2>&1; then
      : # a cluster exists at the root; PGDATA must stay default
    else
      if docker run --rm -v "$PG_VOL:/v" --entrypoint sh alpine -c \
           '[ -n "$(ls -A /v 2>/dev/null)" ]' >/dev/null 2>&1; then
        die "volume $PG_VOL has data postgres will not use; refusing to start.
     A PGDATA override once moved the cluster to a subdirectory and initdb
     silently created an empty one. Inspect the volume, or run ./run-local.sh reset
     to discard it and migrate from zero."
      fi
    fi

    # POSTGRES_DB seeds one database; the second is created by the init script below,
    # because the image only creates what that variable names.
    docker run -d --name pg16 --network "$NETWORK" \
      --network-alias pg16 \
      --restart unless-stopped \
      -e POSTGRES_USER=root \
      -e POSTGRES_PASSWORD=secret \
      -e POSTGRES_DB=tellmi_users \
      -p "$PG_PORT:5432" \
      -v "$PG_VOL:/var/lib/postgresql/data" \
      -v "$REPO_ROOT/deploy/local/init-databases.sh:/docker-entrypoint-initdb.d/10-create-posts-db.sh:ro" \
      --health-cmd 'pg_isready -U root -d tellmi_users' \
      --health-interval 3s --health-timeout 3s --health-retries 20 \
      postgres:16-alpine >/dev/null
    echo "  started pg16 (tellmi_users + tellmi_posts, host port $PG_PORT, volume $PG_VOL)"
  fi

  step "Message bus and cache (shared, not started here)"
  adopt_shared rabbitmq "$EXTERNAL_RABBIT"
  adopt_shared redis "$EXTERNAL_REDIS"

  # Opt-in, because it is only needed with OBSERVABILITY=1. A debug exporter only,
  # so it starts whether or not Tempo and Loki exist.
  #
  # Removed when switching off rather than merely skipped, so toggling the flag does
  # not leave a collector running that the services are no longer pointed at.
  if [ "${OBSERVABILITY:-0}" = "1" ]; then
    step "Observability backends"
    # Tempo for traces and Loki for logs. Both are started unconditionally once
    # observability is on, because the collector's pipeline names both exporters
    # and a pipeline naming an unreachable exporter is a startup error rather than
    # a degraded one -- the collector would refuse to come up at all.
    #
    # The aliases are required, not cosmetic: the collector config addresses them as
    # `tempo:4319` and `loki:3100`, so without the alias those names do not resolve.
    docker rm -f tellmi-tempo >/dev/null 2>&1 || true
    docker run -d --name tellmi-tempo --network "$NETWORK" \
      --network-alias tempo \
      --restart unless-stopped \
      -p 3200:3200 -p 9095:9095 \
      -v "$REPO_ROOT/deploy/observability/configs/tempo/config.yaml:/etc/tempo/config.yaml:ro" \
      -v "$TEMPO_VOL:/var/tempo" \
      grafana/tempo:2.7.1 \
      -config.file=/etc/tempo/config.yaml >/dev/null
    echo "  started tellmi-tempo (API on :3200)"

    docker rm -f tellmi-loki >/dev/null 2>&1 || true
    docker run -d --name tellmi-loki --network "$NETWORK" \
      --network-alias loki \
      --restart unless-stopped \
      -p 3100:3100 \
      -v "$REPO_ROOT/deploy/observability/configs/loki/config.yaml:/etc/loki/config.yaml:ro" \
      -v "$LOKI_VOL:/loki" \
      --user 0:0 \
      grafana/loki:3.6.0 \
      -config.file=/etc/loki/config.yaml >/dev/null
    echo "  started tellmi-loki (API on :3100)"

    step "Prometheus"
    # Static targets by service name; the k8s config's pod discovery cannot work here.
    docker rm -f tellmi-prometheus >/dev/null 2>&1 || true
    docker run -d --name tellmi-prometheus --network "$NETWORK" \
      --restart unless-stopped \
      -p "$PROM_PORT:9090" \
      -v "$REPO_ROOT/deploy/observability/configs/prometheus/docker.yml:/etc/prometheus/prometheus.yml:ro" \
      -v "$PROM_VOL:/prometheus" \
      prom/prometheus:v3.6.0 \
      --config.file=/etc/prometheus/prometheus.yml >/dev/null
    echo "  started tellmi-prometheus (UI on :9090)"

    step "Telemetry collector"
    docker rm -f tellmi-otel-collector >/dev/null 2>&1 || true
    docker run -d --name tellmi-otel-collector --network "$NETWORK" --restart unless-stopped \
      -p 4317:4317 -p 4318:4318 \
      -v "$REPO_ROOT/deploy/observability/configs/otel-collector/config.yaml:/etc/otelcol/config.yaml:ro" \
      otel/opentelemetry-collector-contrib:0.131.0 \
      --config=/etc/otelcol/config.yaml >/dev/null
    echo "  started tellmi-otel-collector (traces -> tempo, logs -> loki)"
  else
    step "Telemetry"
    # Removed rather than left running: they would keep accepting data that nothing
    # is pointed at any more, and their volumes would grow for no reader.
    for name in tellmi-otel-collector tellmi-prometheus tellmi-tempo tellmi-loki; do
      docker rm -f "$name" >/dev/null 2>&1 && echo "  removed $name"
    done
    echo "  disabled (set OBSERVABILITY=1 to run it)"
  fi
}

# --- migrations -------------------------------------------------------------

# Waits for the database, then migrates both schemas to latest.
#
# The same migrate binary the Kubernetes initContainers use, from the same images,
# so there is no second definition of the schema. Running them here rather than in an
# initContainer is the one structural difference from k8s: `docker run` has no
# init-container concept, and these are plain containers, so ordering is this
# script's job.
wait_and_migrate() {
  step "Waiting for the database"
  local waited=0
  until [ "$(docker inspect -f '{{.State.Health.Status}}' pg16 2>/dev/null)" = "healthy" ]; do
    waited=$((waited + 2))
    if [ "$waited" -ge 90 ]; then
      docker logs --tail 20 pg16 >&2 || true
      die "pg16 never became healthy"
    fi
    sleep 2
  done
  echo "  pg16 healthy"

  # Confirms the second database exists. The init script only runs on a fresh volume,
  # so a pre-existing $PG_VOL from a single-database run would not have it, and the
  # posts migration would then fail against a missing database.
  local has_posts
  has_posts="$(docker exec pg16 psql -U root -d postgres -tAc \
    "SELECT 1 FROM pg_database WHERE datname='tellmi_posts'" 2>/dev/null | tr -d '[:space:]')"
  if [ "$has_posts" != "1" ]; then
    echo "  creating tellmi_posts (volume predates it)"
    docker exec pg16 psql -U root -d postgres -c "CREATE DATABASE tellmi_posts OWNER root" >/dev/null
  fi

  step "Migrations"
  migrate_one "$USERS_DSN" "$USERS_IMG"
  migrate_one "$POSTS_DSN" "$POSTS_IMG"
}

migrate_one() {
  local dsn="$1" img="$2"
  local label
  label="$(echo "$dsn" | sed 's|.*/||;s|?.*||')"
  # `up` is a no-op when already at the latest version, so this is safe to re-run.
  local out
  out="$(docker run --rm --network "$NETWORK" --entrypoint sh "$img" -c \
    "migrate -path /app/migration -database '$dsn' up" 2>&1)" || {
      echo "$out" | sed 's/^/    /' >&2
      die "migration failed for $label"
    }
  local applied
  applied="$(echo "$out" | grep -c '/u ' || true)"
  if [ "$applied" -eq 0 ]; then
    echo "  $label: already up to date"
  else
    echo "  $label: applied $applied migration(s)"
  fi
}

# --- app services -----------------------------------------------------------

start_apps() {
  step "Services"
  run_users
  run_posts
  run_gateway
  run_client
}

# The --network-alias calls below are load-bearing, not decoration. Containers are
# named tellmi-<name> so they cannot collide with another project's, but the Go
# services address each other by the bare name in their config (users, posts), so
# each also answers to that shorter name on the same network. Without the alias the
# gateway's gRPC client resolves nothing and every request touching a service blocks
# until it times out -- the symptom is a slow 500, not a DNS error.
run_users() {
  docker rm -f tellmi-users >/dev/null 2>&1 || true
  docker run -d --name tellmi-users --network "$NETWORK" \
    --network-alias users \
    --restart unless-stopped \
    -e DB_SOURCE="$USERS_DSN" \
    -e SERVER_ADDRESS="0.0.0.0:8081" \
    -e HEALTH_ADDRESS="0.0.0.0:8084" \
    -e TOKEN_KEY="$TOKEN_KEY" \
    -e ACCESS_TOKEN_DURATION=15m \
    -e REFRESH_TOKEN_DURATION=720h \
    -e ENVIRONMENT=docker \
    -e RBM_URL="$RBM_URL" \
    "${OTEL_ENV[@]}" \
    "$USERS_IMG" >/dev/null
  echo "  started tellmi-users"
}

run_posts() {
  docker rm -f tellmi-posts >/dev/null 2>&1 || true
  docker run -d --name tellmi-posts --network "$NETWORK" \
    --network-alias posts \
    --restart unless-stopped \
    -e DB_SOURCE="$POSTS_DSN" \
    -e SERVER_ADDRESS="0.0.0.0:8082" \
    -e HEALTH_ADDRESS="0.0.0.0:8085" \
    -e TOKEN_KEY="$TOKEN_KEY" \
    -e ACCESS_TOKEN_DURATION=15m \
    -e REFRESH_TOKEN_DURATION=720h \
    -e ENVIRONMENT=docker \
    -e RBM_URL="$RBM_URL" \
    -e REDIS_URL="$REDIS_URL" \
    "${OTEL_ENV[@]}" \
    "$POSTS_IMG" >/dev/null
  echo "  started tellmi-posts"
}

# The alias is the reason one client image works here and in k8s alike: the client
# has the gateway's address compiled in, and the name it compiled is
# `gateway-service`. Naming this container's network alias the same makes that baked
# value resolve here without a second image.
run_gateway() {
  docker rm -f tellmi-gateway >/dev/null 2>&1 || true
  docker run -d --name tellmi-gateway --network "$NETWORK" --restart unless-stopped \
    --network-alias "$GATEWAY_ALIAS" \
    --network-alias gateway \
    -p 8080:8080 \
    -e SERVER_ADDRESS="0.0.0.0:8080" \
    -e HEALTH_ADDRESS="0.0.0.0:8086" \
    -e GIN_MODE=release \
    -e ENVIRONMENT=docker \
    -e USERS_SERVICE_ADDRESS="users:8081" \
    -e POSTS_SERVICE_ADDRESS="posts:8082" \
    -e TOKEN_KEY="$TOKEN_KEY" \
    "${OTEL_ENV[@]}" \
    "$GATEWAY_IMG" >/dev/null
  echo "  started tellmi-gateway (also answers to '$GATEWAY_ALIAS' on the network)"
}

run_client() {
  docker rm -f tellmi-client >/dev/null 2>&1 || true
  docker run -d --name tellmi-client --network "$NETWORK" --restart unless-stopped \
    -p 3000:3000 \
    -e PORT=3000 -e HOSTNAME=0.0.0.0 -e NODE_ENV=production \
    "$CLIENT_IMG" >/dev/null
  echo "  started tellmi-client"
}

# --- waiting ----------------------------------------------------------------

# Polls the client's own HTTP surface rather than the container state, because
# "Running" says the process started, not that Next finished booting and the gateway
# behind it is reachable.
wait_for_client() {
  step "Waiting for the app"
  local waited=0 code
  while [ "$waited" -lt 90 ]; do
    code="$(curl -s -o /dev/null -w '%{http_code}' --max-time 3 http://127.0.0.1:3000/ 2>/dev/null || echo 000)"
    if [ "$code" = "200" ]; then
      echo "  client responding"
      return 0
    fi
    waited=$((waited + 2))
    sleep 2
  done
  echo "  client did not answer; recent logs:" >&2
  docker logs --tail 25 tellmi-client >&2 || true
  return 1
}

# --- commands ---------------------------------------------------------------

cmd_up() {
  for img in "$USERS_IMG" "$POSTS_IMG" "$GATEWAY_IMG" "$CLIENT_IMG"; do need_image "$img"; done
  start_infra
  wait_and_migrate
  start_apps
  wait_for_client || die "startup failed"
  cmd_status
}

cmd_status() {
  step "Status"
  for name in "${CONTAINERS[@]}"; do
    local state
    state="$(docker inspect -f '{{.State.Status}}' "$name" 2>/dev/null || echo absent)"
    printf "  %-24s %s\n" "$name" "$state"
  done

  # Telemetry mode, because whether the collector is absent or broken looks identical
  # in the list above and the two need different fixes.
  if [ -n "$(docker ps -q --filter name=^/tellmi-otel-collector$ 2>/dev/null)" ]; then
    echo "  telemetry               on (collector running)"
  else
    echo "  telemetry               off (OBSERVABILITY=1 to enable)"
  fi

  step "Endpoints"
  echo "  web        http://localhost:3000"
  echo "  api        http://localhost:8080/api/..."
  echo "  rabbitmq   http://localhost:15672  (your \`rbm\`, guest/guest)"
  echo "  redis      localhost:6379          (your \`redis\`)"
  echo "  database   localhost:$PG_PORT  (root/secret)"
  echo "               tellmi_users and tellmi_posts, two databases in one instance"
  if [ -n "$(docker ps -q --filter name=^/tellmi-prometheus$ 2>/dev/null)" ]; then
    echo "  prometheus http://localhost:$PROM_PORT"
    echo "  tempo      http://localhost:3200"
    echo "  loki       http://localhost:3100"
    echo "  otlp       localhost:4317 (collector; feeds tempo and loki)"
    echo
    echo "  Grafana is not started. It needs no dashboards here: point a datasource"
    echo "  at the three URLs above if you want the UI."
  fi
  echo
  echo "  To prove the client's /api proxy works end to end:"
  echo "    curl -s http://localhost:3000/api/categories"
}

cmd_stop() {
  step "Stopping"
  # Reverse order: callers are removed before the things they call, so nothing logs a
  # connection error on the way out.
  local order=(
    tellmi-client
    tellmi-gateway
    tellmi-posts
    tellmi-users
    tellmi-redis
    tellmi-otel-collector
    tellmi-prometheus
    tellmi-tempo
    tellmi-loki
    tellmi-rabbitmq
    pg16
    # The two-database setup this replaced. Listed explicitly because they are what
    # a previous version of this script created, and rewriting that list to pg16
    # alone left them running: nothing in start_infra referred to them, so nothing
    # removed them either. They are stopped before anything else so a stale pair can
    # never hold port 5432 against the single instance.
    tellmi-posts-postgres
    tellmi-users-postgres
  )
  for name in "${order[@]}"; do
    # is_ours guards every removal: this script must never touch a container it did
    # not create, and the minikube node is also called "tellmi".
    if is_ours "$name"; then
      docker rm -f "$name" >/dev/null 2>&1 && echo "  removed $name"
    fi
  done
  # The network goes too, but only when it is ours and empty.
  #
  # Both conditions, and the first is the important one: "no containers attached" is
  # also true of a network that something else created and is about to use, and
  # deleting that is how minikube was broken earlier. Checking the name is a cheap
  # guard against ever reaching outside this script.
  if docker network inspect "$NETWORK" >/dev/null 2>&1; then
    if [ "$NETWORK" != "tellmi-local" ]; then
      echo "  leaving network $NETWORK alone: not this script's network" >&2
    elif [ -n "$(docker network inspect -f '{{range .Containers}}{{.Name}} {{end}}' "$NETWORK")" ]; then
      echo "  keeping network $NETWORK: still has containers attached" >&2
    else
      docker network rm "$NETWORK" >/dev/null 2>&1 && echo "  removed network $NETWORK"
    fi
  fi
  echo "  volume kept: $PG_VOL"
}

cmd_reset() {
  cmd_stop
  step "Deleting data"
  # Only ever the one volume this script owns. The minikube volumes and anything else
  # on the machine are not touched.
  for vol in "$PG_VOL" "$PROM_VOL" "$TEMPO_VOL" "$LOKI_VOL" tellmi-users-db tellmi-posts-db; do
    if docker volume inspect "$vol" >/dev/null 2>&1; then
      docker volume rm "$vol" >/dev/null 2>&1 && echo "  removed volume $vol"
    fi
  done
  echo "  databases are gone; the next start recreates both and migrates from zero"
}

cmd_logs() {
  local target="${1:-}"
  if [ -n "$target" ]; then
    docker logs -f "$target"
  else
    # Filtered against what actually exists: the collector is opt-in, and passing a
    # name for a container that is not there makes docker logs fail outright.
    local existing=() name
    for name in "${CONTAINERS[@]}"; do
      docker inspect "$name" >/dev/null 2>&1 && existing+=("$name")
    done
    if [ "${#existing[@]}" -eq 0 ]; then
      echo "nothing running; start the stack with ./run-local.sh" >&2
      return 1
    fi
    docker logs -f "${existing[@]}"
  fi
}

case "${1:-up}" in
  up|start)   cmd_up ;;
  status)     cmd_status ;;
  stop|down)  cmd_stop ;;
  reset)      cmd_reset ;;
  logs)       shift; cmd_logs "${1:-}" ;;
  *)          sed -n '2,25p' "$0" | sed 's/^# \?//'; exit 1 ;;
esac